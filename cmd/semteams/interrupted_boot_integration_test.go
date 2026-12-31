//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/service"
	"github.com/stretchr/testify/require"
)

// waitingService never becomes ready: its Start waits until its context ends,
// as a service waiting on something that never comes does.
type waitingService struct {
	*service.BaseService
	starting chan struct{}
}

func (w *waitingService) Start(ctx context.Context) error {
	close(w.starting)
	<-ctx.Done()
	return ctx.Err()
}

// TestStopSignalEndsABootOnTheRealComposition interrupts the production
// composition while its last service is still starting. By then the component
// manager has started every component, so the boot must stop them all.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestStopSignalEndsABootOnTheRealComposition(t *testing.T) {
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	rig.stop()

	waiting := &waitingService{BaseService: service.NewBaseServiceWithOptions("waiting"), starting: make(chan struct{})}
	var components *service.ComponentManager
	rig.compose = func(rt *composedRuntime) {
		svc, ok := rt.manager.GetService("component-manager")
		require.True(t, ok)
		components = svc.(*service.ComponentManager)
		require.NoError(t, rt.manager.RegisterInstance("waiting", waiting))
	}
	rig.boot()
	select {
	case <-waiting.starting:
	case <-time.After(20 * time.Second):
		t.Fatal("the waiting service never started")
	}
	require.NotEmpty(t, components.GetComponentStatus())
	for name, status := range components.GetComponentStatus() {
		require.Equal(t, component.StateStarted, status.State, "%s before the signal", name)
	}

	rt := rig.rt
	rig.rt = nil // this test stops the boot itself
	defer rig.cancel()
	rig.signal()
	select {
	case err := <-rig.done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(30 * time.Second):
		t.Fatal("the stop signal did not end the boot")
	}
	for name, status := range components.GetComponentStatus() {
		require.Equal(t, component.StateStopped, status.State, "%s after the signal", name)
	}
	require.NoError(t, configStop(rt.configManager))
}
