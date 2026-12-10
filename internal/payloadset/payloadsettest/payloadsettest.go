// Package payloadsettest builds payload registries for tests from the
// payloadset owners. It replaces frozen SemStreams payloadbuiltins test
// helpers for the absorbed agent-runtime tests.
package payloadsettest

import (
	"testing"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semteams/internal/payloadset"
)

// NewTestRegistry returns a fresh registry holding the Register payload set,
// failing tb on error.
func NewTestRegistry(tb testing.TB) *payloadregistry.Registry {
	tb.Helper()
	reg := payloadregistry.New()
	if err := payloadset.Register(reg); err != nil {
		tb.Fatalf("payloadsettest.NewTestRegistry: %v", err)
	}
	return reg
}

// NewTestDecoder returns a message decoder bound to NewTestRegistry.
func NewTestDecoder(tb testing.TB) *message.Decoder {
	tb.Helper()
	return message.NewDecoder(NewTestRegistry(tb))
}
