package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/c360studio/semengine/service"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/signin"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// The chain, as run() registers it, refuses a stranger before any route and
// gives the route the caller that sign-in chose.
//
// spec: sign-in / Every backend request has a verified person and role
func TestProductMiddlewareChecksTheCallerFirst(t *testing.T) {
	serve := func(settings *signin.Settings) (status int, caller string) {
		var handler http.Handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			caller = agenticdispatch.IdentityFromRequest(r, "body-claim")
		})
		chain := productMiddleware(signin.New(settings, "acme", "dep1", slog.Default()), nil, nil, slog.Default())
		service.NewServiceManager(service.NewServiceRegistry()).UseHTTPMiddleware(chain...) // the types must fit
		for i := len(chain) - 1; i >= 0; i-- {
			handler = chain[i](handler)
		}
		r := httptest.NewRequest(http.MethodPost, "/teams-loop/chain-pause/decide", nil)
		r.Header.Set("X-User-Id", "someone")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec.Code, caller
	}

	status, caller := serve(&signin.Settings{PublicURL: "https://semteams.example.net"})
	require.Equal(t, http.StatusUnauthorized, status)
	require.Empty(t, caller, "the route must not run")

	off, err := signin.Load("off", "", "")
	require.NoError(t, err)
	status, caller = serve(off)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "acme.dep1.semteams.work.person.local-operator", caller)
}
