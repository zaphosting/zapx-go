package zapx

import (
	"context"
	"time"
)

// JobService polls async operations (GET /jobs/{id}).
type JobService struct{ c *Client }

// Get returns the current state of an operation.
func (s *JobService) Get(ctx context.Context, id string) (*Operation, error) {
	var out operationEnvelope
	if _, err := s.c.do(ctx, "GET", "/jobs/"+pathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return out.Operation, nil
}

// Wait polls the operation until it succeeded or failed. A failed operation
// returns an *OperationError. Use a context deadline to limit the wait.
func (s *JobService) Wait(ctx context.Context, op *Operation) (*Operation, error) {
	if op == nil {
		return nil, nil
	}
	cur := op
	for !cur.Done() {
		if err := sleepCtx(ctx, s.c.pollInterval); err != nil {
			return cur, err
		}
		next, err := s.Get(ctx, cur.ID)
		if err != nil {
			return cur, err
		}
		cur = next
	}
	if cur.Status == OperationFailed {
		return cur, &OperationError{Operation: cur}
	}
	return cur, nil
}

// WaitTimeout is Wait with a timeout.
func (s *JobService) WaitTimeout(ctx context.Context, op *Operation, timeout time.Duration) (*Operation, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return s.Wait(ctx, op)
}
