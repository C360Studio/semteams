package signin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

const (
	loginPath    = "/auth/login"
	callbackPath = "/auth/callback"
	logoutPath   = "/auth/logout"
	sessionPath  = "/auth/session"

	sessionLifetime = 24 * time.Hour
)

// Session is one signed-in browser. Expires is zero when sign-in is off.
type Session struct {
	Person  Person
	Expires time.Time
}

// Service signs people in and holds their sessions in memory. Sessions end at a
// restart, which is also how a change to the sign-in file takes effect.
//
// shortcut: one process, upgrade to a shared session store if SemTeams ever
// runs as more than one backend process.
type Service struct {
	// StreamLimit is the longest a read may run. New sets it to 120 seconds;
	// a test shortens it before the first request.
	StreamLimit time.Duration

	settings *Settings
	org      string
	platform string
	routes   *http.ServeMux
	roles    *http.ServeMux
	logger   *slog.Logger
	client   *http.Client
	now      func() time.Time
	key      attemptKey

	// discovery is held while the provider's metadata is read, so callers that
	// arrive together read it once.
	discovery  sync.Mutex
	discovered *provider

	mu       sync.Mutex
	sessions map[string]Session
}

// New returns the service for checked settings. org and platform are the
// effective ones, which name each person's entity. It contacts nobody: the
// provider's metadata is read at the first sign-in, so SemTeams starts without
// internet.
func New(settings *Settings, org, platform string, logger *slog.Logger) *Service {
	s := &Service{
		StreamLimit: streamLimit,
		settings:    settings,
		org:         org,
		platform:    platform,
		routes:      http.NewServeMux(),
		roles:       roleMux(),
		logger:      logger,
		client:      httpsOnly(http.DefaultClient),
		now:         time.Now,
		key:         attemptKey(randomToken()),
		sessions:    make(map[string]Session),
	}
	s.routes.HandleFunc("GET "+sessionPath, s.handleSession)
	if !settings.Off {
		s.routes.HandleFunc("GET "+loginPath, s.handleLogin)
		s.routes.HandleFunc("GET "+callbackPath, s.handleCallback)
		s.routes.HandleFunc("POST "+logoutPath, s.handleLogout)
	}
	return s
}

// Session returns the caller's session, if it has one that is still valid. When
// sign-in is off, every caller is the built-in local operator.
func (s *Service) Session(r *http.Request) (Session, bool) {
	if s.settings.Off {
		return Session{Person: s.settings.People[0]}, true
	}
	cookie, err := r.Cookie(s.cookieName("session"))
	if err != nil {
		return Session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[cookie.Value]
	if !ok || !s.now().Before(session.Expires) {
		return Session{}, false
	}
	return session, true
}

func (s *Service) startSession(p Person) string {
	now, token := s.now(), randomToken()
	s.mu.Lock()
	defer s.mu.Unlock()
	for old, session := range s.sessions {
		if !now.Before(session.Expires) {
			delete(s.sessions, old)
		}
	}
	s.sessions[token] = Session{Person: p, Expires: now.Add(sessionLifetime)}
	return token
}

// endSession removes the caller's session, if it has one.
func (s *Service) endSession(r *http.Request) {
	cookie, err := r.Cookie(s.cookieName("session"))
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, cookie.Value)
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	p, err := s.provider(r.Context())
	if err != nil {
		s.logger.ErrorContext(r.Context(), "sign-in: the provider cannot be used", slog.String("error", err.Error()))
		s.refuse(w, http.StatusBadGateway, page{Message: "The sign-in provider cannot be used now. The server log has the reason."})
		return
	}
	a := attempt{
		State:    randomToken(),
		Nonce:    randomToken(),
		Verifier: oauth2.GenerateVerifier(),
		ReturnTo: returnPath(r.URL.Query().Get("return_to")),
		Expires:  s.now().Add(attemptLifetime),
	}
	value, err := s.key.seal(a)
	if err != nil {
		s.refuse(w, http.StatusInternalServerError, page{Message: "Sign-in could not start."})
		return
	}
	s.setCookie(w, "attempt", value, attemptLifetime)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, p.oauth.AuthCodeURL(a.State,
		oauth2.S256ChallengeOption(a.Verifier), oauth2.SetAuthURLParam("nonce", a.Nonce)), http.StatusSeeOther)
}

func (s *Service) handleCallback(w http.ResponseWriter, r *http.Request) {
	s.setCookie(w, "attempt", "", -1)
	query := r.URL.Query()
	a, ok := s.attempt(r, query.Get("state"))
	if !ok {
		s.refuse(w, http.StatusBadRequest, page{Message: "This sign-in was not started in this browser, or it took too long."})
		return
	}
	if query.Get("error") != "" || query.Get("code") == "" {
		s.refuse(w, http.StatusForbidden, page{Message: "The provider did not sign you in."})
		return
	}
	p, err := s.provider(r.Context())
	if err != nil {
		s.logger.ErrorContext(r.Context(), "sign-in: the provider cannot be used", slog.String("error", err.Error()))
		s.refuse(w, http.StatusBadGateway, page{Message: "The sign-in provider cannot be used now. The server log has the reason."})
		return
	}
	issuer, subject, err := s.account(r.Context(), p, query.Get("code"), a)
	if err != nil {
		s.logger.WarnContext(r.Context(), "sign-in: the provider's reply was refused", slog.String("error", err.Error()))
		s.refuse(w, http.StatusForbidden, page{Message: "The provider's reply could not be trusted. The server log has the reason."})
		return
	}
	person, ok := s.settings.person(issuer, subject)
	if !ok {
		s.refuse(w, http.StatusForbidden, page{
			Message: "This account is not on the list. To be added, give the operator these two values.",
			Issuer:  issuer, Subject: subject,
		})
		return
	}
	s.endSession(r) // signing in again replaces this browser's session
	token := s.startSession(person)
	s.setCookie(w, "session", token, sessionLifetime)
	s.logger.InfoContext(r.Context(), "sign-in: session started", slog.String("person", person.ID))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, a.ReturnTo, http.StatusSeeOther)
}

// attempt returns the sign-in that this browser started, if state is its state.
func (s *Service) attempt(r *http.Request, state string) (attempt, bool) {
	cookie, err := r.Cookie(s.cookieName("attempt"))
	if err != nil {
		return attempt{}, false
	}
	a, err := s.key.open(cookie.Value, s.now())
	if err != nil || subtle.ConstantTimeCompare([]byte(a.State), []byte(state)) != 1 {
		return attempt{}, false
	}
	return a, true
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.endSession(r)
	s.setCookie(w, "session", "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// sessionAnswer is the body of GET /auth/session.
type sessionAnswer struct {
	SignIn      string          `json:"sign_in"` // "on" or "off"
	Person      sessionPerson   `json:"person"`
	AllPrograms Role            `json:"all_programs,omitempty"`
	Programs    map[string]Role `json:"programs"`
	Expires     time.Time       `json:"expires,omitzero"`
}

type sessionPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	session, ok := s.Session(r)
	if !ok {
		writeRefusal(w, http.StatusUnauthorized, "NOT_SIGNED_IN", "not signed in")
		return
	}
	answer := sessionAnswer{
		SignIn:      "on",
		Person:      sessionPerson{ID: session.Person.ID, Name: session.Person.Name},
		AllPrograms: session.Person.AllPrograms,
		Programs:    session.Person.Programs,
		Expires:     session.Expires,
	}
	if answer.Programs == nil {
		answer.Programs = map[string]Role{}
	}
	if s.settings.Off {
		answer.SignIn = Off
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(answer)
}

func (s *Service) provider(ctx context.Context) (*provider, error) {
	s.discovery.Lock()
	defer s.discovery.Unlock()
	if s.discovered == nil {
		p, err := s.discover(ctx)
		if err != nil {
			return nil, err
		}
		s.discovered = p
	}
	return s.discovered, nil
}

func (s *Service) secure() bool {
	return strings.HasPrefix(s.settings.PublicURL, "https://")
}

// cookieName uses the __Host- prefix on HTTPS, with which a browser accepts the
// cookie only for this exact host. Browsers refuse that prefix without HTTPS.
func (s *Service) cookieName(kind string) string {
	if s.secure() {
		return "__Host-semteams_" + kind
	}
	return "semteams_" + kind
}

// setCookie sets a cookie for this host only. A negative age removes it.
func (s *Service) setCookie(w http.ResponseWriter, kind, value string, age time.Duration) {
	maxAge := int(age / time.Second)
	if age < 0 {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(kind), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure(), SameSite: http.SameSiteLaxMode,
	})
}

// page is what a person sees when sign-in does not finish. Issuer and Subject
// are set only for a real account that is not on the list.
type page struct {
	Message, Issuer, Subject string
}

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>SemTeams sign-in</title></head>
<body>
<h1>Sign-in did not finish</h1>
<p>{{.Message}}</p>
{{if .Subject}}<dl><dt>issuer</dt><dd><code>{{.Issuer}}</code></dd><dt>subject</dt><dd><code>{{.Subject}}</code></dd></dl>
{{end}}<p><a href="` + loginPath + `">Sign in</a></p>
</body>
</html>
`))

// refuse shows a page with no session. The callback address holds the code and
// the state, so the page sends no referring address and loads nothing.
func (s *Service) refuse(w http.ResponseWriter, status int, p page) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = pageTemplate.Execute(w, p)
}
