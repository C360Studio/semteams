package signin

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// streamLimit is the longest a live stream stays open before the browser must
// connect again, which checks the session again.
const streamLimit = 120 * time.Second

// openPaths need no session: container checks and the UI's status light.
var openPaths = map[string]bool{"/health": true, "/healthz": true, "/readyz": true}

// routeRoles is the role on all programs that each backend route needs, as
// http.ServeMux patterns. A route that is not here needs RoleAdmin.
var routeRoles = map[string]Role{
	"GET /teams-dispatch/activity":                 RoleRead,
	"GET /teams-dispatch/loops":                    RoleRead,
	"GET /teams-dispatch/loops/{id}":               RoleRead,
	"GET /trajectory-gateway/trajectories/{id...}": RoleRead,
	"GET /graph/triples":                           RoleRead,
	"GET /graph-gateway/graphql":                   RoleRead,
	"POST /graph-gateway/graphql":                  RoleRead, // SemEngine's GraphQL schema has queries only
	"GET /components/health":                       RoleRead,
	"GET /components/list":                         RoleRead,
	"GET /components/types":                        RoleRead,
	"GET /components/types/{id...}":                RoleRead,
	"GET /message-logger/entries":                  RoleRead,
	"GET /work-graph/observation":                  RoleRead,

	"POST /teams-dispatch/message":             RoleWrite,
	"POST /teams-dispatch/loops/{id}/approval": RoleWrite,
	"POST /teams-loop/chain-pause/decide":      RoleWrite,
	"POST /work-graph/links":                   RoleWrite,
	"DELETE /work-graph/links":                 RoleWrite,
}

// roleMux matches a request against routeRoles the way the backend's own mux
// matches it, so the two cannot read one path differently.
func roleMux() *http.ServeMux {
	mux := http.NewServeMux()
	for pattern := range routeRoles {
		mux.Handle(pattern, http.NotFoundHandler())
	}
	return mux
}

func (s *Service) neededRole(r *http.Request) Role {
	_, pattern := s.roles.Handler(r)
	if role, listed := routeRoles[pattern]; listed {
		return role
	}
	return RoleAdmin
}

// Middleware puts sign-in in front of every backend route. It serves the
// sign-in routes itself, lets the health checks through, and runs any other
// route only for a person whose role on all programs is high enough. The route
// then sees that person's entity ID as the caller, whatever the request claims.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-User-Id")
		switch {
		case strings.HasPrefix(r.URL.Path, "/auth/"):
			s.routes.ServeHTTP(w, r)
			return
		case openPaths[r.URL.Path]:
			next.ServeHTTP(w, r)
			return
		}
		session, ok := s.Session(r)
		if !ok {
			writeRefusal(w, http.StatusUnauthorized, "NOT_SIGNED_IN", "not signed in")
			return
		}
		if need := s.neededRole(r); !session.Person.AllPrograms.includes(need) {
			writeRefusal(w, http.StatusForbidden, "ROLE_TOO_LOW", "this needs the "+string(need)+" role on all programs")
			return
		}
		ctx := agenticdispatch.WithIdentity(r.Context(), s.EntityID(session.Person))
		// Every stream is a GET, and a GET route answers HEAD too. A change is
		// never cut off part way.
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			left := s.timeLeft(session)
			if server, ok := r.Context().Value(http.ServerContextKey).(*http.Server); ok && server.WriteTimeout > 0 {
				left = min(left, server.WriteTimeout) // never longer than the server allows
			}
			deadline := time.Now().Add(left)
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, deadline)
			defer cancel()
			// The context cannot interrupt a write to a client that reads nothing.
			// net/http's own writer always takes a deadline and drops it after the
			// request, so a failure means that something wrapped the writer.
			if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil {
				s.logger.WarnContext(ctx, "sign-in: a response has no write limit", slog.String("error", err.Error()))
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	}))
}

// timeLeft is how long a read may run: to the end of the session or the stream
// limit, whichever is earlier.
func (s *Service) timeLeft(session Session) time.Duration {
	if session.Expires.IsZero() {
		return s.StreamLimit
	}
	return min(s.StreamLimit, session.Expires.Sub(s.now()))
}

func writeRefusal(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"code":"` + code + `","error":"` + message + `"}` + "\n"))
}
