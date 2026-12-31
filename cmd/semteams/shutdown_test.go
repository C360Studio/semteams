package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type lifecycleProbe struct {
	calls          *[]string
	signal         context.CancelFunc // sends the stop signal while the services start
	startContext   context.Context
	stopContext    context.Context
	stopContextErr error
	startError     error
	stopError      error
}

func (p *lifecycleProbe) StartAll(ctx context.Context) error {
	p.startContext = ctx
	p.signal()
	return p.startError
}
func (p *lifecycleProbe) StopAll(ctx context.Context) error {
	if p.calls != nil {
		*p.calls = append(*p.calls, "services")
	}
	p.stopContext = ctx
	p.stopContextErr = ctx.Err()
	return p.stopError
}

// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestShutdownStopsOnAFreshBoundedContext(t *testing.T) {
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	p := &lifecycleProbe{signal: signal}
	if err := runUntilShutdown(ctx, p, nil, time.Second); err != nil {
		t.Fatal(err)
	}
	if p.stopContext == nil {
		t.Fatal("services never stopped")
	}
	if p.stopContextErr != nil {
		t.Fatalf("StopAll got a context the stop signal had ended: %v", p.stopContextErr)
	}
	if _, ok := p.stopContext.Deadline(); !ok {
		t.Fatal("StopAll did not receive the caller shutdown bound")
	}
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestShutdownPropagatesFailure(t *testing.T) {
	want := errors.New("join failed")
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	p := &lifecycleProbe{signal: signal, stopError: want}
	if err := runUntilShutdown(ctx, p, nil, time.Second); !errors.Is(err, want) {
		t.Fatalf("shutdown error = %v", err)
	}
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestStartupFailureDoesNotWaitForSignal(t *testing.T) {
	want := errors.New("readiness refused")
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	p := &lifecycleProbe{signal: signal, startError: want}
	if err := runUntilShutdown(ctx, p, nil, time.Second); !errors.Is(err, want) {
		t.Fatalf("startup error = %v", err)
	}
}

// ruleProbe is the rule configuration manager's Stop.
type ruleProbe struct {
	calls   *[]string
	ctx     context.Context
	ctxErr  error
	stopErr error
}

func (r *ruleProbe) Stop(ctx context.Context) error {
	*r.calls = append(*r.calls, "rules")
	r.ctx, r.ctxErr = ctx, ctx.Err()
	return r.stopErr
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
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
			ctx, signal := context.WithCancel(t.Context())
			defer signal()
			p := &lifecycleProbe{calls: &calls, signal: signal, startError: tc.startErr, stopError: servicesErr}
			rules := &ruleProbe{calls: &calls, stopErr: rulesErr}

			err := runUntilShutdown(ctx, p, rules, time.Second)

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

// blockedStart is a composition whose StartAll waits until its context ends, as
// SemEngine's does while one component's Start waits.
type blockedStart struct {
	lifecycleProbe
	starting chan struct{}
}

func (b *blockedStart) StartAll(ctx context.Context) error {
	close(b.starting)
	<-ctx.Done()
	return ctx.Err()
}

// A stop signal while a component is still starting ends the start, stops the
// rules and then the services on separate live contexts, and is reported as an
// error, so the process does not exit with success.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestStopSignalEndsABootInProgress(t *testing.T) {
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	var calls []string
	b := &blockedStart{lifecycleProbe: lifecycleProbe{calls: &calls}, starting: make(chan struct{})}
	rules := &ruleProbe{calls: &calls}
	done := make(chan error, 1)
	go func() { done <- runUntilShutdown(ctx, b, rules, time.Minute) }()
	<-b.starting
	select {
	case err := <-done:
		t.Fatalf("runUntilShutdown returned before the signal: %v", err)
	default:
	}
	signal()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("interrupted boot = %v, want the start error", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stop signal did not end the boot")
	}
	if len(calls) != 2 || calls[0] != "rules" || calls[1] != "services" {
		t.Fatalf("stop order = %v, want [rules services]", calls)
	}
	if rules.ctxErr != nil || b.stopContextErr != nil {
		t.Fatalf("stopped on ended contexts: rules=%v services=%v", rules.ctxErr, b.stopContextErr)
	}
	_, rulesBounded := rules.ctx.Deadline()
	_, servicesBounded := b.stopContext.Deadline()
	if !rulesBounded || !servicesBounded || rules.ctx == b.stopContext {
		t.Fatalf("bounded: rules=%v services=%v; separate: %v", rulesBounded, servicesBounded, rules.ctx != b.stopContext)
	}
}
