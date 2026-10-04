package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"kea-api/internal/models"
)

// MOCK_MODE replacements for the Postgres stores: everything lives in
// process memory and each organization is lazily seeded with a small set of
// dummy companies and filings so the web app has something to show.

type memoryFiling struct {
	rec  FilingRecord
	body []byte // request snapshot (credentials stripped); may be nil
}

// MemoryFilingStore keeps filings in memory, keyed by filing ID.
type MemoryFilingStore struct {
	mu      sync.Mutex
	filings map[string]*memoryFiling
	seeded  map[string]bool
	seq     int

	// chCounters holds the Companies House Software Filing sequences, keyed by
	// presenter ID. They are platform-wide rather than per-organization,
	// because Companies House requires the identifiers to be unique across
	// the presenter.
	chCounters map[string]*chCounterState
}

// chCounterState is one presenter's transaction and submission sequences.
type chCounterState struct {
	transactionID int64
	submissionID  int64
}

// NewMemoryFilingStore builds the empty in-memory filing store.
func NewMemoryFilingStore() *MemoryFilingStore {
	return &MemoryFilingStore{
		filings:    make(map[string]*memoryFiling),
		seeded:     make(map[string]bool),
		chCounters: make(map[string]*chCounterState),
	}
}

// Ready is always true: the mock store needs no external resources.
func (s *MemoryFilingStore) Ready() bool { return true }

func (s *MemoryFilingStore) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s_mock_%d", prefix, s.seq)
}

// seedDummyData inserts a saved company and two filings the first time an
// org is seen, so a fresh mock session has something to browse.
func (s *MemoryFilingStore) seedDummyData(orgID string) {
	if s.seeded[orgID] {
		return
	}
	s.seeded[orgID] = true

	now := time.Now().UTC()
	draftPayload, _ := json.Marshal(map[string]interface{}{
		"company_id":     "cmp_mock_1",
		"company_number": "12345678",
		"environment":    "sandbox",
		"utr":            "1234567890",
		"period":         models.Period{Start: "2024-04-01", End: "2025-03-31"},
	})
	s.filings["fil_draft_mock_1"] = &memoryFiling{
		rec: FilingRecord{
			FilingID:      "fil_draft_mock_1",
			FilingType:    "ct600",
			OrgID:         orgID,
			CompanyID:     "cmp_mock_1",
			CompanyNumber: "12345678",
			CompanyName:   "Acme Industries Ltd",
			UTR:           "1234567890",
			PeriodEnd:     "2025-03-31",
			Environment:   models.EnvSandbox,
			Status:        "DRAFT",
			CreatedAt:     now.Add(-24 * time.Hour),
			UpdatedAt:     now.Add(-2 * time.Hour),
		},
		body: draftPayload,
	}
	submittedPayload, _ := json.Marshal(map[string]interface{}{
		"company_id":     "cmp_mock_1",
		"company_number": "12345678",
		"utr":            "1234567890",
		"environment":    "sandbox",
		"period":         models.Period{Start: "2023-04-01", End: "2024-03-31"},
		"declarant":      models.Declarant{Name: "Jane Doe", Status: "Director", Date: "2024-06-01"},
		"financials": models.Financials{
			ProfitAndLoss: &models.ProfitAndLoss{
				Turnover:   floatPtr(250000),
				StaffCosts: floatPtr(90000),
			},
			BalanceSheet: &models.BalanceSheet{
				FixedAssets:            floatPtr(40000),
				CurrentAssets:          floatPtr(60000),
				CreditorsWithinOneYear: floatPtr(15000),
				ShareCapital:           floatPtr(1000),
				ProfitAndLossAccount:   floatPtr(84000),
			},
		},
		"ct600": models.CT600Data{},
	})
	acceptedResp, _ := json.Marshal(map[string]interface{}{
		"header": map[string]interface{}{
			"message_details": map[string]interface{}{
				"correlation_id": "mock-correlation-00000000",
			},
		},
	})
	s.filings["fil_test_mock_2"] = &memoryFiling{
		rec: FilingRecord{
			FilingID:          "fil_test_mock_2",
			FilingType:        "ct600",
			OrgID:             orgID,
			CompanyID:         "cmp_mock_1",
			CompanyNumber:     "12345678",
			CompanyName:       "Acme Industries Ltd",
			UTR:               "1234567890",
			PeriodEnd:         "2024-03-31",
			Environment:       models.EnvSandbox,
			Status:            "ACCEPTED",
			HMRCStatus:        "accepted",
			HMRCCorrelationID: "mock-correlation-00000000",
			CreatedAt:         now.Add(-90 * 24 * time.Hour),
			UpdatedAt:         now.Add(-89 * 24 * time.Hour),
			HMRCResponse:      acceptedResp,
		},
		body: submittedPayload,
	}

	rejectedResp, _ := json.Marshal(map[string]interface{}{
		"header": map[string]interface{}{
			"message_details": map[string]interface{}{
				"correlation_id": "mock-correlation-rejected-123",
			},
		},
		"gov_talk_details": map[string]interface{}{
			"gov_talk_errors": map[string]interface{}{
				"error": []map[string]interface{}{
					{
						"raised_by": "HMRC",
						"number":    "3001",
						"type":      "business",
						"message":   "Business validation error: The submission contains invalid elements or figures.",
					},
				},
			},
		},
		"body": map[string]interface{}{
			"error_response": map[string]interface{}{
				"errors": []map[string]interface{}{
					{
						"raised_by": "HMRC",
						"number":    "4010",
						"type":      "business",
						"message":   "Box 150 (Turnover) must match the total turnover reported in the statutory accounts P&L statement.",
						"location":  "/CT600/CompanyTaxCalculation/Income/Trading/Profits",
					},
					{
						"raised_by": "HMRC",
						"number":    "1046",
						"type":      "fatal",
						"message":   "Authentication failed: The provided Government Gateway credentials could not be verified against the UTR.",
						"location":  "/GovTalkMessage/Header/UserDefined/Credentials",
					},
				},
			},
		},
	})
	s.filings["fil_test_mock_rejected"] = &memoryFiling{
		rec: FilingRecord{
			FilingID:          "fil_test_mock_rejected",
			FilingType:        "ct600",
			OrgID:             orgID,
			CompanyID:         "cmp_mock_1",
			CompanyNumber:     "12345678",
			CompanyName:       "Acme Industries Ltd",
			UTR:               "1234567890",
			PeriodEnd:         "2024-03-31",
			Environment:       models.EnvSandbox,
			Status:            "REJECTED",
			HMRCStatus:        "error",
			HMRCCorrelationID: "mock-correlation-rejected-123",
			CreatedAt:         now.Add(-2 * 24 * time.Hour),
			UpdatedAt:         now.Add(-2 * 24 * time.Hour),
			HMRCResponse:      rejectedResp,
		},
		body: submittedPayload,
	}
}

func floatPtr(v float64) *float64 { return &v }

func stringPtr(v string) *string { return &v }

// SeedMockData pre-seeds the dummy rows for an organization so they resolve
// even when a filing is fetched directly without a prior list request.
func (s *MemoryFilingStore) SeedMockData(orgID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)
}

// CreateFiling records a new submission in memory.
func (s *MemoryFilingStore) CreateFiling(_ context.Context, filingID, filingType, orgID, companyID, companyNumber, companyName, utr, periodEnd, environment, status string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)
	now := time.Now().UTC()
	s.filings[filingID] = &memoryFiling{
		rec: FilingRecord{
			FilingID:      filingID,
			FilingType:    filingType,
			OrgID:         orgID,
			CompanyID:     companyID,
			CompanyNumber: companyNumber,
			CompanyName:   companyName,
			UTR:           utr,
			PeriodEnd:     periodEnd,
			Environment:   environment,
			Status:        status,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
		body: append([]byte(nil), payload...),
	}
	return nil
}

// UpdateState transitions a filing's status.
func (s *MemoryFilingStore) UpdateState(_ context.Context, filingID, status, hmrcStatus, hmrcCorrelationID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok {
		return fmt.Errorf("filing %s not found", filingID)
	}
	f.rec.Status = status
	f.rec.HMRCStatus = hmrcStatus
	f.rec.HMRCCorrelationID = hmrcCorrelationID
	f.rec.UpdatedAt = time.Now().UTC()
	return nil
}

// UpdateCHState records a Companies House submission's status and submission
// number, leaving the HMRC columns untouched.
func (s *MemoryFilingStore) UpdateCHState(_ context.Context, filingID, status, chStatus, chSubmissionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok {
		return fmt.Errorf("filing %s not found", filingID)
	}
	f.rec.Status = status
	f.rec.CHStatus = chStatus
	f.rec.CHSubmissionID = chSubmissionID
	f.rec.UpdatedAt = time.Now().UTC()
	return nil
}

// NextCHTransactionID implements CHCounterRepository.
func (s *MemoryFilingStore) NextCHTransactionID(_ context.Context, presenterID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chCounter(presenterID)
	c.transactionID++
	return c.transactionID, nil
}

// NextCHSubmissionID implements CHCounterRepository.
func (s *MemoryFilingStore) NextCHSubmissionID(_ context.Context, presenterID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.chCounter(presenterID)
	c.submissionID++
	return c.submissionID, nil
}

// chCounter returns the counter row for a presenter, creating it on first use.
// The caller must hold s.mu.
func (s *MemoryFilingStore) chCounter(presenterID string) *chCounterState {
	c, ok := s.chCounters[presenterID]
	if !ok {
		c = &chCounterState{}
		s.chCounters[presenterID] = c
	}
	return c
}

// GetState returns the filing's status and HMRC correlation ID.
func (s *MemoryFilingStore) GetState(_ context.Context, filingID string) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok {
		return "", "", fmt.Errorf("filing %s not found", filingID)
	}
	return f.rec.Status, f.rec.HMRCCorrelationID, nil
}

// GetFiling returns a copy of the full record.
func (s *MemoryFilingStore) GetFiling(_ context.Context, filingID string) (*FilingRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok {
		return nil, fmt.Errorf("filing %s not found", filingID)
	}
	out := f.rec
	out.Payload = append([]byte(nil), f.body...)
	return &out, nil
}

// ListFilings returns the org's filings, newest first.
func (s *MemoryFilingStore) ListFilings(_ context.Context, orgID string) ([]FilingRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)

	var out []FilingRecord
	for id := range s.filings {
		f := s.filings[id]
		if f.rec.OrgID != orgID {
			continue
		}
		rec := f.rec
		rec.Payload = append([]byte(nil), f.body...)
		out = append(out, rec)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].CreatedAt.After(out[i].CreatedAt) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

// UpsertDraft inserts or refreshes a draft; only drafts can be overwritten.
func (s *MemoryFilingStore) UpsertDraft(_ context.Context, rec *FilingRecord, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(rec.OrgID)
	existing, ok := s.filings[rec.FilingID]
	if ok && existing.rec.Status != "DRAFT" {
		return fmt.Errorf("filing %s left DRAFT state", rec.FilingID)
	}
	stored := *rec
	if stored.CreatedAt.IsZero() {
		stored.CreatedAt = time.Now().UTC()
	}
	stored.UpdatedAt = time.Now().UTC()
	stored.Status = "DRAFT"
	s.filings[rec.FilingID] = &memoryFiling{rec: stored, body: append([]byte(nil), payload...)}
	return nil
}
func (s *MemoryFilingStore) DeleteDraft(ctx context.Context, orgID, filingID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok || f.rec.OrgID != orgID {
		return false, nil
	}
	if f.rec.Status != "DRAFT" {
		return false, nil
	}
	delete(s.filings, filingID)
	return true, nil
}
func (s *MemoryFilingStore) SaveResponse(ctx context.Context, filingID string, response json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.filings[filingID]
	if !ok {
		return fmt.Errorf("filing %s not found", filingID)
	}
	f.rec.HMRCResponse = response
	return nil
}

// MemoryCompanyStore keeps company profiles in memory, keyed by ID.
type MemoryCompanyStore struct {
	mu        sync.Mutex
	companies map[string]*CompanyRecord
	seeded    map[string]bool
	seq       int
}

// NewMemoryCompanyStore builds the empty in-memory company store.
func NewMemoryCompanyStore() *MemoryCompanyStore {
	return &MemoryCompanyStore{
		companies: make(map[string]*CompanyRecord),
		seeded:    make(map[string]bool),
	}
}

// Ready is always true: the mock store needs no external resources.
func (s *MemoryCompanyStore) Ready() bool { return true }

// seedDummyData inserts a saved company the first time an org is seen. The
// ID matches the seeded draft filing's company_id so resuming it works.
func (s *MemoryCompanyStore) seedDummyData(orgID string) {
	if s.seeded[orgID] {
		return
	}
	s.seeded[orgID] = true
	s.companies["cmp_mock_1"] = &CompanyRecord{
		ID:            "cmp_mock_1",
		OrgID:         orgID,
		CompanyNumber: "12345678",
		CompanyName:   "Acme Industries Ltd",
		UTR:           "1234567890",
		Address: &models.Address{
			Line1:      "12 Foundry Road",
			City:       "Sheffield",
			PostalCode: "S3 8AL",
		},
		PrincipalActivities: "Manufacture of machine tools",
		CreatedAt:           time.Now().UTC().Add(-30 * 24 * time.Hour),
	}
}

// SeedMockData pre-seeds the dummy rows for an organization so they resolve
// even when a company is fetched directly without a prior list request.
func (s *MemoryCompanyStore) SeedMockData(orgID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)
}

// CreateCompany saves a new profile; duplicate numbers are rejected like the
// UNIQUE(org_id, company_number) constraint would.
func (s *MemoryCompanyStore) CreateCompany(_ context.Context, c *CompanyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(c.OrgID)
	for _, existing := range s.companies {
		if existing.OrgID == c.OrgID && existing.CompanyNumber == c.CompanyNumber {
			return fmt.Errorf("company %s already exists for org", c.CompanyNumber)
		}
	}
	if c.ID == "" {
		s.seq++
		c.ID = fmt.Sprintf("cmp_mock_new_%d", s.seq)
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	s.companies[c.ID] = c
	return nil
}

// GetCompany fetches by ID within an org.
func (s *MemoryCompanyStore) GetCompany(_ context.Context, orgID, id string) (*CompanyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.companies[id]
	if !ok || c.OrgID != orgID {
		return nil, fmt.Errorf("company %s not found", id)
	}
	out := *c
	return &out, nil
}

// GetCompanyByNumber fetches by registration number within an org.
func (s *MemoryCompanyStore) GetCompanyByNumber(_ context.Context, orgID, companyNumber string) (*CompanyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)
	for _, c := range s.companies {
		if c.OrgID == orgID && c.CompanyNumber == companyNumber {
			out := *c
			return &out, nil
		}
	}
	return nil, fmt.Errorf("company %s not found", companyNumber)
}

// ListCompanies returns the org's companies, newest first.
func (s *MemoryCompanyStore) ListCompanies(_ context.Context, orgID string) ([]CompanyRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seedDummyData(orgID)

	var out []CompanyRecord
	for _, c := range s.companies {
		if c.OrgID == orgID {
			out = append(out, *c)
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].CreatedAt.After(out[i].CreatedAt) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

// DeleteCompany removes a profile; missing IDs report pgx.ErrNoRows parity.
func (s *MemoryCompanyStore) DeleteCompany(_ context.Context, orgID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.companies[id]
	if !ok || c.OrgID != orgID {
		return fmt.Errorf("company %s not found", id)
	}
	delete(s.companies, id)
	return nil
}
