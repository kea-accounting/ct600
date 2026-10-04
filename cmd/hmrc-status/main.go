// Command hmrc-status re-queries HMRC's Transaction Engine about a submission
// that Kea has already sent, and prints the verdict verbatim.
//
// It exists because a filing stored only the response Kea happened to receive
// at the moment it gave up: for a submission filed before the polling loop
// learned to read the qualifier, that response is frequently just HMRC's
// "queued, poll me again" acknowledgement, which says nothing about whether
// the return was ultimately accepted. The correlation ID recorded against the
// filing is enough to ask again, and no Gateway credentials are needed to
// poll — only the envelope's Class and GatewayTest flag, both supplied here.
//
//	go run ./cmd/hmrc-status -correlation-id 27F59ADFD5E44EC293CCE933AEF9569C
//	go run ./cmd/hmrc-status -correlation-id <id> -sandbox
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"kea-api/internal/envload"
	"kea-api/internal/hmrc"
	"kea-api/internal/service"
)

// Poll endpoints the Transaction Engine hands back. Only reached when -url is
// omitted; a filing on an unexpected gateway can be polled by passing its
// ResponseEndPoint explicitly.
const (
	defaultLivePollURL    = "https://transaction-engine.tax.service.gov.uk/poll"
	defaultSandboxPollURL = "https://test-transaction-engine.tax.service.gov.uk/poll"
)

func main() {
	envload.LoadDotEnv()

	correlationID := flag.String("correlation-id", "", "HMRC correlation ID of the submission to re-query (required)")
	sandbox := flag.Bool("sandbox", false, "query the test gateway instead of the live Transaction Engine")
	url := flag.String("url", "", "poll endpoint override; defaults to the sandbox or live poll URL")
	gatewayTest := flag.Int("gateway-test", -1, "GatewayTest flag to send: 1 for the test gateway, 0 for live. Defaults to matching -sandbox.")
	attempts := flag.Int("attempts", 12, "maximum number of polls before giving up")
	wait := flag.Duration("wait", 0, "override the wait between polls; 0 means honour HMRC's requested interval")
	showXML := flag.Bool("xml", false, "print HMRC's raw response document for every poll")
	flag.Parse()

	if *correlationID == "" {
		fmt.Fprintln(os.Stderr, "hmrc-status: -correlation-id is required")
		flag.Usage()
		os.Exit(2)
	}
	if *attempts < 1 {
		fmt.Fprintln(os.Stderr, "hmrc-status: -attempts must be at least 1")
		os.Exit(2)
	}

	pollURL := *url
	if pollURL == "" {
		pollURL = defaultLivePollURL
		if *sandbox {
			pollURL = defaultSandboxPollURL
		}
	}
	test := 0
	switch {
	case *gatewayTest >= 0:
		test = *gatewayTest
	case *sandbox:
		test = 1
	}

	envelope, err := buildPollEnvelope(*correlationID, test)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hmrc-status: %v\n", err)
		os.Exit(1)
	}

	client := hmrc.NewClient(pollURL)
	interval := 10 * time.Second

	for attempt := 1; attempt <= *attempts; attempt++ {
		fmt.Printf("\n--- poll %d/%d against %s ---\n", attempt, *attempts, pollURL)
		time.Sleep(interval)

		resp, err := client.SubmitToWithHeaders(pollURL, envelope, nil)
		if resp != nil {
			if *showXML && resp.Raw != "" {
				fmt.Println(resp.Raw)
			}
			if next := resp.PollURL(); next != "" {
				pollURL = next
			}
		}
		if err != nil {
			// HMRC answered, and the answer was no. The client has already
			// formatted the reasons; the raw document carries the detail.
			fmt.Printf("\nSUBMISSION FAILED\n%s\n", err)
			if resp != nil && resp.Raw != "" && !*showXML {
				fmt.Printf("\nRaw response:\n%s\n", resp.Raw)
			}
			os.Exit(1)
		}

		if errs := resp.Errors(); len(errs) > 0 {
			fmt.Printf("\nSUBMISSION FAILED\n%s\n", hmrc.FormatErrors(errs))
			os.Exit(1)
		}
		qualifier := strings.ToLower(strings.TrimSpace(resp.Header.MessageDetails.Qualifier))
		interval = time.Duration(resp.EffectivePollInterval()) * time.Second
		if interval <= 0 {
			interval = 10 * time.Second
		}

		// An explicit -wait overrides the interval HMRC asked for.
		if *wait > 0 {
			interval = *wait
		}

		switch qualifier {
		case hmrc.QualifierResponse:
			fmt.Printf("\nSUBMISSION ACCEPTED by HMRC (correlation ID %s)\n", *correlationID)
			if resp.Raw != "" && !*showXML {
				fmt.Printf("\nRaw response:\n%s\n", resp.Raw)
			}
			return
		case hmrc.QualifierError:
			fmt.Printf("\nSUBMISSION FAILED: HMRC returned an error qualifier with no detail\n")
			if resp.Raw != "" && !*showXML {
				fmt.Printf("\nRaw response:\n%s\n", resp.Raw)
			}
			os.Exit(1)
		default:
			fmt.Printf("HMRC has not produced a verdict yet (qualifier %q); polling again in %s\n", qualifier, interval)
		}
	}

	fmt.Printf("\nNo verdict after %d polls. HMRC may still be processing; re-run with a larger -attempts.\n", *attempts)
	os.Exit(1)
}

// buildPollEnvelope renders the GovTalk poll request for a correlation ID.
// BuildPollMessage copies the envelope's Class and GatewayTest flag from the
// original submission, so a minimal stand-in carrying just those two is
// enough — the real return (and its Gateway credentials, which are never
// stored) is not needed to poll.
func buildPollEnvelope(correlationID string, gatewayTest int) ([]byte, error) {
	stand := fmt.Sprintf(
		`<GovTalkMessage xmlns="http://www.govtalk.gov.uk/CM/envelope"><EnvelopeVersion>2.0</EnvelopeVersion>`+
			`<Header><MessageDetails><Class>HMRC-CT-CT600</Class><Qualifier>request</Qualifier>`+
			`<Function>submit</Function><Transformation>XML</Transformation><GatewayTest>%d</GatewayTest>`+
			`</MessageDetails></Header></GovTalkMessage>`,
		gatewayTest,
	)
	return service.BuildPollMessage([]byte(stand), correlationID)
}
