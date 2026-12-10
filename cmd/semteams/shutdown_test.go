package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type lifecycleProbe struct {
	calls        *[]string
	signal       chan struct{}
	startContext context.Context
	stopContext  context.Context
	startError   error
	stopError    error
}

func (p *lifecycleProbe) StartAll(ctx context.Context) error {
	p.startContext = ctx
	close(p.signal)
	return p.startError
}
func (p *lifecycleProbe) StopAll(ctx context.Context) error {
	if p.calls != nil {
		*p.calls = append(*p.calls, "services")
	}
	p.stopContext = ctx
	if p.startContext.Err() != nil {
		return errors.New("runtime canceled before controlled shutdown")
	}
	return p.stopError
}

// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestShutdownKeepsStartAuthorityLiveAndBoundsStop(t *testing.T) {
	p := &lifecycleProbe{signal: make(chan struct{})}
	if err := runUntilShutdown(t.Context(), p, nil, p.signal, time.Second); err != nil {
		t.Fatal(err)
	}
	if p.stopContext == nil {
		t.Fatal("services never stopped")
	}
	if _, ok := p.stopContext.Deadline(); !ok {
		t.Fatal("StopAll did not receive the caller shutdown bound")
	}
}

// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestShutdownPropagatesFailure(t *testing.T) {
	want := errors.New("join failed")
	p := &lifecycleProbe{signal: make(chan struct{}), stopError: want}
	if err := runUntilShutdown(t.Context(), p, nil, p.signal, time.Second); !errors.Is(err, want) {
		t.Fatalf("shutdown error = %v", err)
	}
}

// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestStartupFailureDoesNotWaitForSignal(t *testing.T) {
	want := errors.New("readiness refused")
	p := &lifecycleProbe{signal: make(chan struct{}), startError: want}
	if err := runUntilShutdown(t.Context(), p, nil, p.signal, time.Second); !errors.Is(err, want) {
		t.Fatalf("startup error = %v", err)
	}
}

// ruleProbe is the rule configuration manager's Stop.
type ruleProbe struct {
	calls   *[]string
	ctx     context.Context
	stopErr error
}

func (r *ruleProbe) Stop(ctx context.Context) error {
	*r.calls = append(*r.calls, "rules")
	r.ctx = ctx
	return r.stopErr
}

// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestShutdownStopsRulesFirstAndStillStopsServices(t *testing.T) {
	for _, tc := range []struct {
		name     string
		startErr error
	}{
		{name: "after a booted run"},
		{name: "after a failed StartAll", startErr: errors.New("readiness refused")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			rulesErr := errors.New("rule manager stop failed")
			servicesErr := errors.New("services stop failed")
			p := &lifecycleProbe{calls: &calls, signal: make(chan struct{}), startError: tc.startErr, stopError: servicesErr}
			rules := &ruleProbe{calls: &calls, stopErr: rulesErr}

			err := runUntilShutdown(t.Context(), p, rules, p.signal, time.Second)

			if len(calls) != 2 || calls[0] != "rules" || calls[1] != "services" {
				t.Fatalf("stop order = %v, want [rules services]", calls)
			}
			for _, want := range []error{rulesErr, servicesErr} {
				if !errors.Is(err, want) {
					t.Fatalf("error %v does not report %v", err, want)
				}
			}
			if tc.startErr != nil && !errors.Is(err, tc.startErr) {
				t.Fatalf("error %v does not report the start failure", err)
			}
			if _, ok := rules.ctx.Deadline(); !ok {
				t.Fatal("rules.Stop did not get a bounded context")
			}
			if _, ok := p.stopContext.Deadline(); !ok {
				t.Fatal("StopAll did not get a bounded context")
			}
			if rules.ctx == p.stopContext {
				t.Fatal("rules.Stop and StopAll shared one context; each needs a fresh bound")
			}
		})
	}
}
