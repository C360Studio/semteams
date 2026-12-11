package agenticmodel_test

import (
	"context"
	"time"
)

// boundedStop runs one cleanup call under a fresh finite context, so a wedged
// owner fails the test instead of hanging the binary until go test's timeout
// (scripts/cleanup-roots-check.sh).
func boundedStop(stop func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return stop(ctx)
}
