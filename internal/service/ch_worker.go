package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"kea-api/internal/ch"
	"kea-api/internal/repository"
)

// chSubmitSem bounds concurrent Companies House submission cycles, mirroring
// pollSem's protection for the HMRC pollers.
var chSubmitSem = make(chan struct{}, 16)

// Polling tuning lives in vars so tests can shrink them. CH processing is
// not real-time, so production polls every 30s for up to an hour.
var (
	chPollInterval    = 30 * time.Second
	chMaxPollAttempts = 120
)

// CHSubmission describes one Companies House accounts filing: the packaged
// accounts document and the company it files for.
type CHSubmission struct {
	ZipPackage    []byte
	CompanyNumber string
	CompanyName   string
	PeriodStart   string
	PeriodEnd     string
	AccountsType  string
}

// RunCHSubmissionCycle transmits an accounts filing to Companies House and
// polls the transaction until Companies House accepts or rejects it. The
// lifecycle mirrors RunPollingCycle: TRANSMITTING -> POLLING ->
// ACCEPTED/REJECTED, recorded in the filing's ch_status /
// ch_submission_number fields.
func RunCHSubmissionCycle(ctx context.Context, filingID string, sub CHSubmission, client *ch.SubmitClient, ds *repository.FilingStore) error {
	chSubmitSem <- struct{}{}
	defer func() { <-chSubmitSem }()

	ds.UpdateCHState(ctx, filingID, string(StateTransmitting), "submitting", "")

	// 1. Open the transaction envelope.
	txn, err := client.CreateTransaction(ctx, sub.CompanyNumber, sub.CompanyName)
	if err != nil {
		ds.UpdateCHState(ctx, filingID, string(StateRejected), "create_transaction_failed", "")
		return err
	}

	// 2. Attach the accounts-filing resource.
	accountsFilingID, err := client.ConfirmCompany(ctx, txn.ID, sub.CompanyNumber, sub.CompanyName)
	if err != nil {
		ds.UpdateCHState(ctx, filingID, string(StateRejected), "confirm_company_failed", txn.ID)
		return err
	}

	// 3. Declare the package type and upload the packaged accounts.
	if err := client.SetPackageType(ctx, txn.ID, accountsFilingID, ch.PackageTypeUKSEF); err != nil {
		ds.UpdateCHState(ctx, filingID, string(StateRejected), "package_type_failed", txn.ID)
		return err
	}
	fileID, err := client.UploadPackage(ctx, txn.ID, accountsFilingID, sub.ZipPackage)
	if err != nil {
		ds.UpdateCHState(ctx, filingID, string(StateRejected), "upload_failed", txn.ID)
		return err
	}

	// 4. Close the transaction: the filing is now immutable and processing.
	if err := client.CloseTransaction(ctx, txn.ID); err != nil {
		ds.UpdateCHState(ctx, filingID, string(StateRejected), "close_transaction_failed", txn.ID)
		return err
	}
	ds.UpdateCHState(ctx, filingID, string(StatePolling), "submitted", txn.ID)
	log.Printf("ch filing %s: transaction %s closed (file %s), polling for outcome", filingID, txn.ID, fileID)

	// 5. Poll the transaction until Companies House resolves it. The
	// bounded loop mirrors the HMRC poller so a stuck submission cannot
	// poll forever. Transient poll errors retry on the next attempt; only
	// a terminal CH status ends the filing.
	for attempt := range chMaxPollAttempts {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(chPollInterval):
			status, pollErr := client.GetTransactionStatus(ctx, txn.ID)
			if pollErr != nil {
				log.Printf("ch filing %s: poll error (attempt %d): %v", filingID, attempt+1, pollErr)
				continue
			}

			for _, filing := range status.Filings {
				switch filing.Status {
				case "accepted":
					ds.UpdateCHState(ctx, filingID, string(StateAccepted), "accepted", txn.ID)
					log.Printf("ch filing %s ACCEPTED (transaction %s)", filingID, txn.ID)
					return nil
				case "rejected":
					ds.UpdateCHState(ctx, filingID, string(StateRejected), "rejected", txn.ID)
					return fmt.Errorf("companies house rejected transaction %s", txn.ID)
				}
			}
			log.Printf("ch filing %s still processing (transaction %s)", filingID, txn.ID)
		}
	}

	ds.UpdateCHState(ctx, filingID, string(StateRejected), "poll_timeout", txn.ID)
	return fmt.Errorf("companies house polling exceeded %d attempts for filing %s", chMaxPollAttempts, filingID)
}
