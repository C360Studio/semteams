package deliverylane

import (
	"context"
	"time"
)

// StreamProbes is how many times AwaitStream looks for a stream.
const StreamProbes = 30

// AwaitStream runs probe until it succeeds, ctx ends, or StreamProbes attempts
// have failed, backing off from 100ms to 2s between attempts. It reports whether
// the stream was found. When ctx ends first, also during the last probe, it
// returns ctx's own error, so a caller never reports an interrupted wait as a
// missing stream; false with a nil error means the attempts are spent.
func AwaitStream(ctx context.Context, probe func(context.Context) error) (bool, error) {
	interval := 100 * time.Millisecond
	for attempt := 1; ; attempt++ {
		if probe(ctx) == nil {
			return true, nil
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if attempt == StreamProbes {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(interval):
			interval = min(interval*2, 2*time.Second)
		}
	}
}
