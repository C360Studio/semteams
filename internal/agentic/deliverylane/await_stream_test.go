package deliverylane

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

var errProbe = errors.New("stream not found")

// The bubble's clock makes the back-off instant and exact. The expected total is
// worked out by hand: 0.1+0.2+0.4+0.8+1.6 seconds, then 24 waits of 2 seconds.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestAwaitStreamSpendsItsAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probes, begin := 0, time.Now()
		found, err := AwaitStream(t.Context(), func(context.Context) error { probes++; return errProbe })
		require.NoError(t, err, "spent attempts are the caller's to report")
		require.False(t, found)
		require.Equal(t, 30, probes)
		require.Equal(t, 51100*time.Millisecond, time.Since(begin))
	})
}

// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestAwaitStreamFindsALateStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probes := 0
		found, err := AwaitStream(t.Context(), func(context.Context) error {
			if probes++; probes < 3 {
				return errProbe
			}
			return nil
		})
		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, 3, probes)
	})
}

// A caller that ends its wait gets its own error, never "not found": between two
// probes, and during the last one, after which there is no wait left to notice it.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestAwaitStreamReportsTheCallersError(t *testing.T) {
	t.Run("deadline between probes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			found, err := AwaitStream(ctx, func(context.Context) error { return errProbe })
			require.ErrorIs(t, err, context.DeadlineExceeded)
			require.False(t, found)
		})
	})
	t.Run("cancelled during the last probe", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			probes := 0
			found, err := AwaitStream(ctx, func(ctx context.Context) error {
				if probes++; probes == 30 {
					cancel()
					<-ctx.Done()
				}
				return errProbe
			})
			require.Equal(t, 30, probes)
			require.ErrorIs(t, err, context.Canceled)
			require.False(t, found)
		})
	})
}
