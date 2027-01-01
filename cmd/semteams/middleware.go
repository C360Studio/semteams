package main

import (
	"log/slog"

	"github.com/c360studio/semengine/service"

	"github.com/c360studio/semteams/cmd/semteams/chainpause"
	"github.com/c360studio/semteams/cmd/semteams/signin"
)

// productMiddleware returns the chain in front of every backend HTTP route.
// Index 0 sees a request first (service.HTTPMiddleware).
//
//  1. Sign-in checks the session and the role, and sets the caller. It is first
//     so that nothing else answers a caller it refuses.
//  2. Chain-pause serves POST /teams-loop/chain-pause/decide (ADR-037). It reads
//     the caller that sign-in set, and passes everything through when its
//     handler is nil.
//
// To add panic recovery, put it at index 0. To log the caller, add after sign-in.
func productMiddleware(signIn *signin.Service, chainPauseHTTP *chainpause.HTTPHandler, logger *slog.Logger) []service.HTTPMiddleware {
	return []service.HTTPMiddleware{
		signIn.Middleware,
		chainpause.HTTPMiddleware(chainPauseHTTP, logger),
	}
}
