package filing

import (
	"context"
	"sync"
	"testing"
)

func TestMemoryCounterNumbersFromOne(t *testing.T) {
	c := NewMemoryCounter(0, 0)
	ctx := context.Background()

	tx, err := c.NextTransactionID(ctx)
	if err != nil {
		t.Fatalf("NextTransactionID: %v", err)
	}
	if tx != "1" {
		t.Errorf("first transaction ID = %q, want 1", tx)
	}

	sub, err := c.NextSubmissionNumber(ctx)
	if err != nil {
		t.Fatalf("NextSubmissionNumber: %v", err)
	}
	if sub != "S00001" {
		t.Errorf("first submission number = %q, want S00001", sub)
	}
}

func TestMemoryCounterResumesFromStart(t *testing.T) {
	c := NewMemoryCounter(41, 6)
	ctx := context.Background()

	if got, _ := c.NextTransactionID(ctx); got != "42" {
		t.Errorf("transaction ID = %q, want 42", got)
	}
	if got, _ := c.NextSubmissionNumber(ctx); got != "S00007" {
		t.Errorf("submission number = %q, want S00007", got)
	}
}

// TestMemoryCounterIsUniqueUnderConcurrency guards the invariant Companies House
// depends on: no transaction ID or submission number may ever be handed out
// twice.
func TestMemoryCounterIsUniqueUnderConcurrency(t *testing.T) {
	const workers, each = 16, 100

	c := NewMemoryCounter(0, 0)
	ctx := context.Background()

	var mu sync.Mutex
	txSeen := map[string]bool{}
	subSeen := map[string]bool{}

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < each; j++ {
				tx, err := c.NextTransactionID(ctx)
				if err != nil {
					t.Errorf("NextTransactionID: %v", err)
					return
				}
				sub, err := c.NextSubmissionNumber(ctx)
				if err != nil {
					t.Errorf("NextSubmissionNumber: %v", err)
					return
				}
				mu.Lock()
				if txSeen[tx] {
					t.Errorf("transaction ID %q issued twice", tx)
				}
				if subSeen[sub] {
					t.Errorf("submission number %q issued twice", sub)
				}
				txSeen[tx] = true
				subSeen[sub] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if len(txSeen) != workers*each {
		t.Errorf("got %d distinct transaction IDs, want %d", len(txSeen), workers*each)
	}
	if len(subSeen) != workers*each {
		t.Errorf("got %d distinct submission numbers, want %d", len(subSeen), workers*each)
	}

	// Current reports the next values without consuming them.
	nextTx, nextSub := c.Current()
	if nextTx != int64(workers*each+1) {
		t.Errorf("next transaction ID = %d, want %d", nextTx, workers*each+1)
	}
	if nextSub != int64(workers*each+1) {
		t.Errorf("next submission number = %d, want %d", nextSub, workers*each+1)
	}
}

func TestMemoryCounterCurrentDoesNotConsume(t *testing.T) {
	c := NewMemoryCounter(0, 0)
	c.Current()
	c.Current()

	tx, _ := c.NextTransactionID(context.Background())
	if tx != "1" {
		t.Errorf("Current consumed a value: next transaction ID = %q, want 1", tx)
	}
}
