//go:build integration

package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// portThief hands out freePorts' choice with one port already held by another
// listener for its first `steals` calls: the state left by a process that takes
// a port between the probe's close and the runtime's bind (#463). It listens on
// every interface, as the runtime does; a loopback listener need not conflict.
type portThief struct {
	stealMetrics  bool // take the metrics port instead of the HTTP port
	steals, calls int
	http, metrics int // the last pair handed out
}

func (p *portThief) ports(t *testing.T) (int, int) {
	t.Helper()
	p.calls++
	p.http, p.metrics = freePorts(t)
	if p.calls <= p.steals {
		listener, err := net.Listen("tcp", ":0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		taken := &p.http
		if p.stealMetrics {
			taken = &p.metrics
		}
		*taken = listener.Addr().(*net.TCPAddr).Port
	}
	return p.http, p.metrics
}

// requireServing checks that the rig answers on the last pair handed out, so a
// retry used its fresh ports and not the pair the first attempt stored.
func (p *portThief) requireServing(t *testing.T) {
	t.Helper()
	for _, url := range []string{
		fmt.Sprintf("http://127.0.0.1:%d/healthz", p.http),
		fmt.Sprintf("http://127.0.0.1:%d/metrics", p.metrics),
	} {
		response, err := http.Get(url) //nolint:noctx // bounded by the test's own timeout
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		require.Equal(t, http.StatusOK, response.StatusCode, url)
	}
}

// settledSubscriptions is the broker connection's subscription count once it
// has held for a second: subscribers leave on their own goroutines after their
// context ends.
func (r *ruleRig) settledSubscriptions() int {
	r.t.Helper()
	conn := r.broker.Client.GetConnection()
	count, since := conn.NumSubscriptions(), time.Now()
	require.Eventually(r.t, func() bool {
		if now := conn.NumSubscriptions(); now != count {
			count, since = now, time.Now()
		}
		return time.Since(since) >= time.Second
	}, 20*time.Second, 20*time.Millisecond, "the subscription count never settled")
	return count
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Boot runs on the effective configuration
func TestRuleRigBootsAgainAfterLosingAPort(t *testing.T) {
	rig := startRuleRig(t, []string{"research/01-coordinator-research-spawn.json"}, nil)
	for _, tc := range []struct {
		name         string
		stealMetrics bool
	}{{"http", false}, {"metrics", true}} {
		t.Run(tc.name, func(t *testing.T) {
			rig.stop()
			thief := &portThief{stealMetrics: tc.stealMetrics, steals: 1}
			rig.ports = thief.ports
			require.NoError(t, rig.tryBoot())
			require.Equal(t, 2, thief.calls, "the second attempt chooses fresh ports")
			thief.requireServing(t)
		})
	}

	t.Run("bounded", func(t *testing.T) {
		rig.stop()
		subscriptions := rig.settledSubscriptions()
		thief := &portThief{steals: maxBootAttempts + 1}
		rig.ports = thief.ports
		err := rig.tryBoot()
		require.ErrorIs(t, err, syscall.EADDRINUSE)
		require.Equal(t, maxBootAttempts, thief.calls)
		require.Nil(t, rig.rt, "a failed boot leaves no runtime")
		require.LessOrEqual(t, rig.settledSubscriptions(), subscriptions, "failed boots leave no subscriber behind")
	})
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Boot runs on the effective configuration
func TestRuleRigLostPort(t *testing.T) {
	bind := fmt.Errorf("start services: %w", &net.OpError{Op: "listen", Err: syscall.EADDRINUSE})
	require.True(t, lostPort(bind))
	require.True(t, lostPort(fmt.Errorf("boot: %w", errors.Join(bind, nil))), "a clean shutdown joins nothing")
	require.False(t, lostPort(nil))
	require.False(t, lostPort(errors.New("start services: refused")))
	require.False(t, lostPort(&net.OpError{Op: "listen", Err: syscall.EACCES}))
	require.False(t, lostPort(fmt.Errorf("boot: %w", errors.Join(bind, errors.New("stop services: timeout")))),
		"a boot whose cleanup failed is not retried")
}
