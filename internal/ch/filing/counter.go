package filing

import (
	"context"
	"fmt"
	"strconv"
	"sync"
)

// Counter supplies the two monotonic identifiers the gateway requires.
//
// Companies House rejects a submission whose TransactionID has already been
// used by the presenter, and it addresses submissions by a SubmissionNumber
// that must be unique within the presenter. Both therefore have to be strictly
// increasing and durable across process restarts.
type Counter interface {
	// NextTransactionID returns an unused transaction ID for this presenter.
	NextTransactionID(ctx context.Context) (string, error)

	// NextSubmissionNumber returns an unused submission number in the
	// Companies House "S00001" form.
	NextSubmissionNumber(ctx context.Context) (string, error)
}

// MemoryCounter is a process-local Counter. It is safe for concurrent use.
//
// It is appropriate for tests, for the local mock server, and for a
// single-instance deployment. It is NOT safe across restarts or across
// multiple processes: after a restart both sequences begin again, and the
// gateway will reject the first reused identifier. A multi-instance deployment
// must supply a Counter backed by shared durable storage instead.
type MemoryCounter struct {
	mu       sync.Mutex
	tx       int64
	sub      int64
	txPrefix string
}

// NewMemoryCounter returns a MemoryCounter whose first transaction ID is
// startTx+1 and whose first submission number is startSub+1, matching the
// reference implementation, which numbers both from 1.
func NewMemoryCounter(startTx, startSub int64) *MemoryCounter {
	return &MemoryCounter{tx: startTx, sub: startSub}
}

// NextTransactionID implements Counter.
func (c *MemoryCounter) NextTransactionID(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tx++
	return strconv.FormatInt(c.tx, 10), nil
}

// FormatSubmissionNumber renders a submission sequence value in the
// Companies House S%05d form. It is exported so that every Counter
// implementation formats submission numbers identically.
func FormatSubmissionNumber(n int64) string {
	return fmt.Sprintf("S%05d", n)
}

// NextSubmissionNumber implements Counter, returning the Companies House
// S%05d form.
func (c *MemoryCounter) NextSubmissionNumber(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sub++
	return FormatSubmissionNumber(c.sub), nil
}

// Current reports the values that NextTransactionID and NextSubmissionNumber
// would hand out next, without consuming them. It exists so tests can assert
// the submitted identifiers.
func (c *MemoryCounter) Current() (tx int64, sub int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tx + 1, c.sub + 1
}
