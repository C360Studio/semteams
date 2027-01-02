package signin

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// signedInAs returns a service and the cookie of a session for p.
func signedInAs(t *testing.T, p Person) (*Service, *http.Cookie) {
	t.Helper()
	s := New(&Settings{PublicURL: "http://localhost:3100", People: []Person{p}}, "acme", "dep1", slog.New(slog.DiscardHandler))
	return s, &http.Cookie{Name: "semteams_session", Value: s.startSession(p)}
}

// answer sends one request through the middleware and reports whether the route
// ran, and for whom.
func answer(s *Service, cookie *http.Cookie, r *http.Request) (status int, caller string) {
	if cookie != nil {
		r.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller = agenticdispatch.IdentityFromRequest(r, "body-claim")
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, r)
	return rec.Code, caller
}

// The list is written by hand from the routes that the backend serves, so a
// change to the table in the code has to be made here too.
//
// spec: sign-in / Every backend request has a verified person and role
func TestEachRouteNeedsItsRole(t *testing.T) {
	routes := map[string][]string{
		"read": {
			"GET /teams-dispatch/loops", "GET /teams-dispatch/loops/abc", "GET /teams-dispatch/activity",
			"GET /trajectory-gateway/trajectories/abc", "GET /graph/triples?subject=x", "POST /graph-gateway/graphql",
			"GET /graph-gateway/graphql", "GET /components/health", "GET /components/list", "GET /components/types",
			"GET /components/types/rule-processor", "GET /message-logger/entries?limit=5",
			"GET /work-graph/observation",
		},
		"write": {
			"POST /teams-dispatch/message", "POST /teams-dispatch/loops/abc/approval", "POST /teams-loop/chain-pause/decide",
			"POST /work-graph/links", "DELETE /work-graph/links",
		},
		"admin": {
			"GET /teams-dispatch/debug/state", "GET /teams-dispatch/commands", "GET /teams-dispatch/health",
			"GET /components/config/teams-loop", "GET /components/status/teams-loop", "GET /components/flowgraph",
			"GET /components/validate", "GET /components/paths", "GET /message-logger/kv/AGENT_LOOPS",
			"GET /message-logger/kv/AGENT_LOOPS/watch", "GET /message-logger/trace/abc", "GET /message-logger/stats",
			"GET /message-logger/subjects", "GET /storage-observability/report", "GET /services", "GET /services/health",
			"GET /openapi.json", "GET /docs", "GET /", "GET /a-new-route", "GET /work-graph/links",
			// Chain-pause answers any POST whose path ends so, whatever comes first.
			"POST /anything/chain-pause/decide", "POST /health/chain-pause/decide",
			// Another method, and a path that a mux would rewrite.
			"DELETE /teams-dispatch/loops/abc", "POST /graph/triples",
			"GET /trajectory-gateway/trajectories/../../components/config/teams-loop",
		},
	}
	rank := map[string]int{"": 0, "read": 1, "write": 2, "admin": 3}
	for need, list := range routes {
		for _, route := range list {
			method, target, _ := strings.Cut(route, " ")
			for has, level := range rank {
				s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: Role(has), Programs: map[string]Role{
					"alpha": RoleAdmin, "*": RoleAdmin, "all_programs": RoleAdmin,
				}})
				status, caller := answer(s, cookie, httptest.NewRequest(method, target, nil))
				if level >= rank[need] {
					require.Equal(t, http.StatusOK, status, "%s as %q", route, has)
					require.Equal(t, "acme.dep1.semteams.work.person.ada", caller)
				} else {
					require.Equal(t, http.StatusForbidden, status, "%s as %q", route, has)
					require.Empty(t, caller, "the route ran")
				}
				status, caller = answer(s, nil, httptest.NewRequest(method, target, nil))
				require.Equal(t, http.StatusUnauthorized, status, "%s with no session", route)
				require.Empty(t, caller, "the route ran")
			}
		}
	}
	s, _ := signedInAs(t, Person{ID: "ada"})
	for _, path := range []string{"/health", "/healthz", "/readyz"} {
		status, _ := answer(s, nil, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, status, path)
	}
}

// spec: sign-in / Every backend request has a verified person and role
func TestAClaimedNameIsIgnored(t *testing.T) {
	s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleWrite})
	r := httptest.NewRequest(http.MethodPost, "/teams-dispatch/loops/abc/approval", nil)
	r.Header.Set("X-User-Id", "ben")
	_, caller := answer(s, cookie, r)
	require.Equal(t, "acme.dep1.semteams.work.person.ada", caller)
	require.Empty(t, r.Header.Get("X-User-Id"))
}

// spec: sign-in / Every backend request has a verified person and role
func TestAChangeFromAnotherSiteIsRefused(t *testing.T) {
	signedIn, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleAdmin})
	settings, err := Load("off", "", "")
	require.NoError(t, err)
	off := New(settings, "acme", "dep1", slog.New(slog.DiscardHandler))
	for _, s := range []*Service{signedIn, off} {
		r := httptest.NewRequest(http.MethodPost, "/teams-dispatch/message", nil)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		status, caller := answer(s, cookie, r)
		require.Equal(t, http.StatusForbidden, status)
		require.Empty(t, caller)
	}
}

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestSignInOff(t *testing.T) {
	settings, err := Load("off", "", "")
	require.NoError(t, err)
	s := New(settings, "acme", "dep1", slog.New(slog.DiscardHandler))
	r := httptest.NewRequest(http.MethodGet, "/components/config/teams-loop", nil)
	r.Header.Set("X-User-Id", "someone")
	status, caller := answer(s, nil, r)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "acme.dep1.semteams.work.person.local-operator", caller)

	rec := httptest.NewRecorder()
	s.Middleware(http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/session", nil))
	require.JSONEq(t, `{"sign_in":"off","person":{"id":"local-operator","name":"Local operator"},"all_programs":"admin","programs":{}}`, rec.Body.String())
	status, caller = answer(s, nil, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	require.Equal(t, http.StatusNotFound, status)
	require.Empty(t, caller)
}

// streamServer serves routes that stay open until their request ends, as the
// activity stream and the bucket watch do, with a write timeout far above the
// stream limit.
func streamServer(t *testing.T, s *Service) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "open\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})))
	server.Config.WriteTimeout = 10 * time.Minute
	server.Start()
	t.Cleanup(server.Close)
	return server
}

func openStream(t *testing.T, url string, cookie *http.Cookie) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	r.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(r)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// waitForEnd reads the stream to its end, which must come within 10 seconds.
func waitForEnd(t *testing.T, resp *http.Response) {
	t.Helper()
	ended := make(chan error, 1)
	go func() {
		// The write limit can cut the last bytes, so the end may be an error.
		_, err := io.Copy(io.Discard, resp.Body)
		ended <- err
	}()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the stream outlived its limit")
	}
}

// spec: sign-in / A live stream does not outlive its session
func TestAStreamEndsAfterSignOut(t *testing.T) {
	require.Equal(t, 120*time.Second, New(&Settings{}, "acme", "dep1", nil).StreamLimit)
	for _, path := range []string{"/teams-dispatch/activity", "/message-logger/kv/AGENT_LOOPS/watch"} {
		s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleAdmin})
		s.StreamLimit = time.Second
		server := streamServer(t, s)
		stream := openStream(t, server.URL+path, cookie)
		line, err := bufio.NewReader(stream.Body).ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, "open\n", line)

		signOut, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/auth/logout", nil)
		require.NoError(t, err)
		signOut.AddCookie(cookie)
		resp, err := http.DefaultClient.Do(signOut)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Equal(t, http.StatusNoContent, resp.StatusCode)

		waitForEnd(t, stream)
		require.Equal(t, http.StatusUnauthorized, openStream(t, server.URL+path, cookie).StatusCode)
	}
}

// spec: sign-in / A live stream does not outlive its session
func TestAStreamEndsWithItsSession(t *testing.T) {
	for _, path := range []string{"/teams-dispatch/activity", "/message-logger/kv/AGENT_LOOPS/watch"} {
		s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleAdmin})
		// The stream limit stays at 120 seconds, and the session ends in one.
		session := s.sessions[cookie.Value]
		session.Expires = time.Now().Add(time.Second)
		s.sessions[cookie.Value] = session
		server := streamServer(t, s)
		stream := openStream(t, server.URL+path, cookie)
		require.Equal(t, http.StatusOK, stream.StatusCode)
		waitForEnd(t, stream)
		require.Equal(t, http.StatusUnauthorized, openStream(t, server.URL+path, cookie).StatusCode)
	}
}

// deadlineRecorder records the write deadlines that a handler sets.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	set []time.Time
}

func (r *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	r.set = append(r.set, t)
	return nil
}

// Reads and writes of one request end together: at the stream limit, or at an
// earlier end of the session or of the server's own write timeout. A GET route
// answers HEAD as well.
//
// spec: sign-in / A live stream does not outlive its session
func TestAReadHasOneLimitForItsWrites(t *testing.T) {
	cases := map[string]struct {
		sessionLeft, serverTimeout, want time.Duration
	}{
		"stream limit":         {time.Hour, 10 * time.Minute, 120 * time.Second},
		"no server timeout":    {time.Hour, 0, 120 * time.Second},
		"session ends sooner":  {30 * time.Second, 10 * time.Minute, 30 * time.Second},
		"server ends it first": {time.Hour, 20 * time.Second, 20 * time.Second},
	}
	for name, tc := range cases {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(name+" "+method, func(t *testing.T) {
				s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleRead})
				session := s.sessions[cookie.Value]
				session.Expires = time.Now().Add(tc.sessionLeft)
				s.sessions[cookie.Value] = session
				r := httptest.NewRequest(method, "/teams-dispatch/activity", nil)
				r.AddCookie(cookie)
				r = r.WithContext(context.WithValue(r.Context(), http.ServerContextKey, &http.Server{WriteTimeout: tc.serverTimeout}))
				w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
				var reads time.Time
				s.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					reads, _ = r.Context().Deadline()
				})).ServeHTTP(w, r)
				require.NotEmpty(t, w.set)
				writes := w.set[len(w.set)-1]
				require.Equal(t, writes, reads)
				require.WithinDuration(t, time.Now().Add(tc.want), writes, 5*time.Second)
			})
		}
	}
}

// The handler writes without looking at its request, as the bucket watch does
// while it sends an event, and the client reads nothing. The server itself
// would wait ten minutes.
//
// spec: sign-in / A live stream does not outlive its session
func TestAStalledClientCannotHoldAStreamOpen(t *testing.T) {
	for _, path := range []string{"/teams-dispatch/activity", "/message-logger/kv/AGENT_LOOPS/watch"} {
		t.Run(path, func(t *testing.T) {
			s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleAdmin})
			s.StreamLimit = time.Second
			ended := make(chan error, 1)
			server := httptest.NewUnstartedServer(s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				chunk := make([]byte, 1<<20)
				for range 1000 { // far more than the socket buffers hold
					if _, err := w.Write(chunk); err != nil {
						ended <- err
						return
					}
				}
				ended <- nil
			})))
			server.Config.WriteTimeout = 10 * time.Minute
			server.Start()
			t.Cleanup(server.Close)
			t.Cleanup(server.CloseClientConnections) // frees the handler if the limit failed
			require.Equal(t, http.StatusOK, openStream(t, server.URL+path, cookie).StatusCode)
			select {
			case err := <-ended:
				require.ErrorIs(t, err, os.ErrDeadlineExceeded)
			case <-time.After(10 * time.Second):
				t.Fatal("the stalled write outlived the limit")
			}
		})
	}
}

// A change runs to its end, even when the session has a moment left.
//
// spec: sign-in / A live stream does not outlive its session
func TestAChangeHasNoStreamLimit(t *testing.T) {
	s, cookie := signedInAs(t, Person{ID: "ada", AllPrograms: RoleAdmin})
	r := httptest.NewRequest(http.MethodPost, "/teams-dispatch/message", nil)
	r.AddCookie(cookie)
	s.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, limited := r.Context().Deadline()
		require.False(t, limited)
	})).ServeHTTP(httptest.NewRecorder(), r)
}
