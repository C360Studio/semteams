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

// NewWithSubset returns a fresh registry holding only the payloads the given
// register functions add, failing tb on error. It ports frozen SemStreams
// payloadregistry.NewWithSubset (payloadregistry/testing.go:32 at 8b99efe9),
// which SemEngine does not ship.
func NewWithSubset(tb testing.TB, regs ...func(*payloadregistry.Registry) error) *payloadregistry.Registry {
	tb.Helper()
	reg := payloadregistry.New()
	for _, fn := range regs {
		if err := fn(reg); err != nil {
			tb.Fatalf("payloadsettest.NewWithSubset: %v", err)
		}
	}
	return reg
}
