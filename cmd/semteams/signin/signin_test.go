package signin

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/stretchr/testify/require"
)

const testClient = "semteams-client"

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

// standIn is an OpenID Connect provider over HTTPS. It signs its own tokens and
// checks PKCE itself, so it shares no code with the package under test.
type standIn struct {
	*httptest.Server
	t         *testing.T
	key       *rsa.PrivateKey
	signWith  *rsa.PrivateKey
	metadata  map[string]any // replaces discovered values
	claims    map[string]any // replaces token claims; nil removes one
	challenge string
	nonce     string
	subject   string
	exchanges atomic.Int32
}

func newStandIn(t *testing.T) *standIn {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	p := &standIn{t: t, key: key, signWith: key, subject: "1001", metadata: map[string]any{}, claims: map[string]any{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		doc := map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		}
		maps.Copy(doc, p.metadata)
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", p.token)
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *standIn) token(w http.ResponseWriter, r *http.Request) {
	p.exchanges.Add(1)
	_, secret, _ := r.BasicAuth()
	if secret == "" {
		secret = r.PostFormValue("client_secret")
	}
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	w.Header().Set("Content-Type", "application/json")
	if secret != testSecret || b64(sum[:]) != p.challenge || r.PostFormValue("code") != "good-code" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"` + secret + `"}`))
		return
	}
	claims := map[string]any{
		"iss": p.URL, "sub": p.subject, "aud": testClient, "nonce": p.nonce,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		"name": "Ada", "email": "ada@example.net",
	}
	for name, value := range p.claims {
		if claims[name] = value; value == nil {
			delete(claims, name)
		}
	}
	body, err := json.Marshal(claims)
	require.NoError(p.t, err)
	signed := b64([]byte(`{"alg":"RS256","kid":"k1"}`)) + "." + b64(body)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.signWith, crypto.SHA256, digest[:])
	require.NoError(p.t, err)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "unused", "token_type": "Bearer", "id_token": signed + "." + b64(signature),
	})
}

// browser keeps cookies between requests, as one browser does.
type browser struct {
	t       *testing.T
	svc     *Service
	cookies map[string]string
}

func (b *browser) send(r *http.Request) *http.Response {
	b.t.Helper()
	for name, value := range b.cookies {
		r.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	b.svc.Middleware(http.NotFoundHandler()).ServeHTTP(rec, r)
	resp := rec.Result()
	for _, c := range resp.Cookies() {
		if b.cookies[c.Name] = c.Value; c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		}
	}
	return resp
}

func (b *browser) get(target string) *http.Response {
	b.t.Helper()
	return b.send(httptest.NewRequest(http.MethodGet, target, nil))
}

// begin starts a sign-in and hands the provider what it would have been sent.
func (b *browser) begin(p *standIn, returnTo string) url.Values {
	b.t.Helper()
	resp := b.get("/auth/login?return_to=" + url.QueryEscape(returnTo))
	require.Equal(b.t, http.StatusSeeOther, resp.StatusCode)
	sent, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(b.t, err)
	require.Equal(b.t, p.URL+"/authorize", sent.Scheme+"://"+sent.Host+sent.Path)
	q := sent.Query()
	p.challenge, p.nonce = q.Get("code_challenge"), q.Get("nonce")
	return q
}

func (b *browser) finish(state string) *http.Response {
	b.t.Helper()
	return b.get("/auth/callback?" + url.Values{"code": {"good-code"}, "state": {state}}.Encode())
}

func (b *browser) signedIn() bool {
	b.t.Helper()
	return b.get("/auth/session").StatusCode == http.StatusOK
}

// start returns a service for the provider, its clock and its log.
func start(t *testing.T, p *standIn) (*browser, *time.Time, *bytes.Buffer) {
	t.Helper()
	settings := &Settings{
		PublicURL: "http://localhost:3100", Issuer: p.URL, ClientID: testClient, clientSecret: testSecret,
		People: []Person{{ID: "ada", Name: "Ada", Issuer: p.URL, Subject: "1001", Programs: map[string]Role{"alpha": RoleRead}}},
	}
	log := &bytes.Buffer{}
	now := time.Now()
	svc := New(settings, "acme", "dep1", slog.New(slog.NewTextHandler(log, nil)))
	svc.client = httpsOnly(p.Client())
	svc.now = func() time.Time { return now }
	t.Cleanup(func() { require.NotContains(t, log.String(), testSecret) })
	return &browser{t: t, svc: svc, cookies: map[string]string{}}, &now, log
}

func bodyOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	var buf bytes.Buffer
	_, err := buf.ReadFrom(resp.Body)
	require.NoError(t, err)
	return buf.String()
}

// spec: sign-in / Only a listed account gets a session
func TestAListedPersonSignsIn(t *testing.T) {
	p := newStandIn(t)
	b, now, _ := start(t, p)
	require.False(t, b.signedIn())

	q := b.begin(p, "/work?item=a%2Fb%231")
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	require.Equal(t, "openid", q.Get("scope"))
	require.Equal(t, "http://localhost:3100/auth/callback", q.Get("redirect_uri"))

	resp := b.finish(q.Get("state"))
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/work?item=a%2Fb%231", resp.Header.Get("Location"))

	var answer map[string]any
	require.NoError(t, json.Unmarshal([]byte(bodyOf(t, b.get("/auth/session"))), &answer))
	require.Equal(t, map[string]any{"id": "ada", "name": "Ada"}, answer["person"])
	require.Equal(t, map[string]any{"alpha": "read"}, answer["programs"])
	require.NotContains(t, answer, "all_programs")
	require.Equal(t, "on", answer["sign_in"])

	*now = now.Add(24*time.Hour - time.Second)
	require.True(t, b.signedIn())
	*now = now.Add(time.Second)
	require.False(t, b.signedIn(), "a session lasts at most 24 hours")
}

// spec: sign-in / Only a listed account gets a session
func TestCookiesAreForThisHostOnly(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	b.svc.settings.PublicURL = "https://semteams.example.net"
	login := b.get("/auth/login")
	location, err := url.Parse(login.Header.Get("Location"))
	require.NoError(t, err)
	p.challenge, p.nonce = location.Query().Get("code_challenge"), location.Query().Get("nonce")
	callback := b.finish(location.Query().Get("state"))

	for _, c := range append(login.Cookies(), callback.Cookies()...) {
		require.True(t, strings.HasPrefix(c.Name, "__Host-"), c.Name)
		require.True(t, c.HttpOnly && c.Secure, c.Name)
		require.Equal(t, http.SameSiteLaxMode, c.SameSite)
		require.Empty(t, c.Domain)
		require.Equal(t, "/", c.Path)
	}
	require.Len(t, callback.Cookies(), 2, "the attempt is cleared and the session is set")
}

// spec: sign-in / Only a listed account gets a session
func TestAnUnlistedAccountSeesItsTwoValues(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	p.subject = "<9>" // the page must escape what the provider sent
	resp := b.finish(b.begin(p, "/").Get("state"))

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Equal(t, "no-referrer", resp.Header.Get("Referrer-Policy"))
	body := bodyOf(t, resp)
	require.Contains(t, body, p.URL)
	require.Contains(t, body, "&lt;9&gt;")
	require.False(t, b.signedIn(), "the same name and email as a listed person is not enough")
}

// spec: sign-in / Only a listed account gets a session
func TestSigningOut(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	b.finish(b.begin(p, "/").Get("state"))
	old := maps.Clone(b.cookies)

	require.Equal(t, http.StatusMethodNotAllowed, b.get("/auth/logout").StatusCode)
	fromElsewhere := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	fromElsewhere.Header.Set("Sec-Fetch-Site", "cross-site")
	require.Equal(t, http.StatusForbidden, b.send(fromElsewhere).StatusCode)
	require.True(t, b.signedIn())

	own := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	own.Header.Set("Sec-Fetch-Site", "same-origin")
	require.Equal(t, http.StatusNoContent, b.send(own).StatusCode)
	b.cookies = old
	require.False(t, b.signedIn(), "the old cookie must not work")

	// A session that has already ended, here or at a restart, is no error.
	again := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	require.Equal(t, http.StatusNoContent, b.send(again).StatusCode)
	require.Empty(t, b.cookies)
}

// A refused or repeated callback leaves an open session alone.
//
// spec: sign-in / Only a listed account gets a session
func TestAFailedSignInKeepsTheOpenSession(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	state := b.begin(p, "/").Get("state")
	b.finish(state)

	repeated := b.finish(state)
	require.Equal(t, http.StatusBadRequest, repeated.StatusCode, "a reply counts once")
	require.NotContains(t, bodyOf(t, repeated), "not signed in")
	require.True(t, b.signedIn())

	p.subject = "9999"
	require.Equal(t, http.StatusForbidden, b.finish(b.begin(p, "/").Get("state")).StatusCode)
	require.True(t, b.signedIn())
}

// Browsers drop a cookie over 4096 bytes. Some characters grow when they are
// stored, so the limit is on the cookie and not on the address.
//
// spec: sign-in / Only a listed account gets a session
func TestTheAttemptFitsInACookie(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	for address, want := range map[string]string{
		"/work?q=" + strings.Repeat("a", 1990):  "/work?q=" + strings.Repeat("a", 1990),
		"/work?q=" + strings.Repeat("&", 30):    "/work?q=" + strings.Repeat("&", 30),
		"/work?q=" + strings.Repeat("&", 600):   "/",
		"/work?q=" + strings.Repeat("<a>", 300): "/",
		"/work?q=" + strings.Repeat("a", 4000):  "/",
	} {
		login := b.get("/auth/login?return_to=" + url.QueryEscape(address))
		require.Less(t, len(login.Header.Get("Set-Cookie")), 4096, address)
		sent, err := url.Parse(login.Header.Get("Location"))
		require.NoError(t, err)
		p.challenge, p.nonce = sent.Query().Get("code_challenge"), sent.Query().Get("nonce")
		require.Equal(t, want, b.finish(sent.Query().Get("state")).Header.Get("Location"))
	}
}

// spec: sign-in / Only a listed account gets a session
func TestSigningInAgainEndsTheEarlierSession(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	b.finish(b.begin(p, "/").Get("state"))
	old := maps.Clone(b.cookies)
	b.finish(b.begin(p, "/").Get("state"))
	require.True(t, b.signedIn())
	b.cookies = old
	require.False(t, b.signedIn())
}

// spec: sign-in / Only a listed account gets a session
func TestTheReturnAddressStaysOnThisSite(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	for _, address := range []string{
		"https://evil.example", "//evil.example", `/\evil.example`, "/\t/evil.example", "evil.example", "", "/auth/login", "javascript:alert(1)",
		"/" + strings.Repeat("a", 4000),
	} {
		resp := b.finish(b.begin(p, address).Get("state"))
		require.Equal(t, "/", resp.Header.Get("Location"), "%q", address)
	}
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestATokenThatCannotBeTrusted(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	cases := map[string]func(p *standIn){
		"nonce":                func(p *standIn) { p.claims["nonce"] = "another" },
		"no nonce":             func(p *standIn) { p.claims["nonce"] = nil },
		"issuer":               func(p *standIn) { p.claims["iss"] = "https://other.example.net" },
		"signature":            func(p *standIn) { p.signWith = other },
		"expired":              func(p *standIn) { p.claims["exp"] = time.Now().Add(-time.Minute).Unix() },
		"empty subject":        func(p *standIn) { p.claims["sub"] = "" },
		"another audience":     func(p *standIn) { p.claims["aud"] = "other-client" },
		"mixed audience":       func(p *standIn) { p.claims["aud"] = []string{testClient, "other-client"} },
		"authorized party":     func(p *standIn) { p.claims["azp"] = "other-client" },
		"empty authorized one": func(p *standIn) { p.claims["azp"] = "" },
		"null authorized one":  func(p *standIn) { p.claims["azp"] = json.RawMessage("null") },
		"numeric authorized":   func(p *standIn) { p.claims["azp"] = 7 },
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			p := newStandIn(t)
			b, _, _ := start(t, p)
			// An empty subject must be refused as such, not as an unlisted one.
			b.svc.settings.People = append(b.svc.settings.People, Person{ID: "nobody", Issuer: p.URL})
			spoil(p)
			resp := b.finish(b.begin(p, "/").Get("state"))
			require.Equal(t, http.StatusForbidden, resp.StatusCode)
			require.Contains(t, bodyOf(t, resp), "could not be trusted")
			require.EqualValues(t, 1, p.exchanges.Load())
			require.False(t, b.signedIn())
		})
	}

	t.Run("own authorized party is fine", func(t *testing.T) {
		p := newStandIn(t)
		b, _, _ := start(t, p)
		p.claims["azp"] = testClient
		b.finish(b.begin(p, "/").Get("state"))
		require.True(t, b.signedIn())
	})
}

// go-oidc accepts this one spelling of Google's issuer without https.
//
// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestTheIssuerMustMatchExactly(t *testing.T) {
	s := &Service{settings: &Settings{Issuer: "https://accounts.google.com", ClientID: testClient}}
	err := s.checkToken(&oidc.IDToken{Issuer: "accounts.google.com", Subject: "1", Audience: []string{testClient}}, "")
	require.ErrorContains(t, err, "issuer")
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestAnInsecureProviderAddress(t *testing.T) {
	var reached atomic.Int32
	insecure := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(insecure.Close)
	for _, name := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		for _, address := range []string{insecure.URL + "/x", strings.Replace(insecure.URL, "127.0.0.1", "localhost", 1), ""} {
			p := newStandIn(t)
			b, _, log := start(t, p)
			p.metadata[name] = address
			resp := b.get("/auth/login")
			require.Equal(t, http.StatusBadGateway, resp.StatusCode, "%s=%q", name, address)
			require.Empty(t, resp.Header.Get("Location"))
			require.Empty(t, resp.Cookies())
			require.Contains(t, log.String(), name)

			// The metadata is read again next time, so a repaired provider works.
			delete(p.metadata, name)
			require.Equal(t, http.StatusSeeOther, b.get("/auth/login").StatusCode)
		}
	}

	moved := httptest.NewTLSServer(http.RedirectHandler(insecure.URL, http.StatusFound))
	t.Cleanup(moved.Close)
	p := newStandIn(t)
	b, _, _ := start(t, p)
	b.svc.settings.Issuer, b.svc.client = moved.URL, httpsOnly(moved.Client())
	require.Equal(t, http.StatusBadGateway, b.get("/auth/login").StatusCode)
	require.Zero(t, reached.Load(), "nothing may be sent to an insecure address")
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestACallbackThisBrowserDidNotStart(t *testing.T) {
	const cookie = "semteams_attempt"
	cases := map[string]func(b *browser, now *time.Time, state *string){
		"no cookie":   func(b *browser, _ *time.Time, _ *string) { delete(b.cookies, cookie) },
		"other state": func(_ *browser, _ *time.Time, state *string) { *state = "another" },
		"no state":    func(_ *browser, _ *time.Time, state *string) { *state = "" },
		"too old":     func(_ *browser, now *time.Time, _ *string) { *now = now.Add(10 * time.Minute) },
		// The state and every other value still match; only the signature does not.
		"changed cookie": func(b *browser, _ *time.Time, _ *string) {
			payload, signature, _ := strings.Cut(b.cookies[cookie], ".")
			data, err := base64.RawURLEncoding.DecodeString(payload)
			require.NoError(b.t, err)
			changed := strings.Replace(string(data), `"return_to":"/"`, `"return_to":"https://evil.example"`, 1)
			require.NotEqual(b.t, string(data), changed)
			b.cookies[cookie] = b64([]byte(changed)) + "." + signature
		},
		"cookie from before a restart": func(b *browser, _ *time.Time, _ *string) { b.svc.key = attemptKey(randomToken()) },
		"unsigned cookie": func(b *browser, _ *time.Time, _ *string) {
			b.cookies[cookie], _, _ = strings.Cut(b.cookies[cookie], ".")
		},
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			p := newStandIn(t)
			b, now, _ := start(t, p)
			state := b.begin(p, "/").Get("state")
			spoil(b, now, &state)
			resp := b.finish(state)
			require.Equal(t, http.StatusBadRequest, resp.StatusCode)
			require.Zero(t, p.exchanges.Load(), "the code must not be exchanged")
			require.Len(t, resp.Cookies(), 1)
			require.Equal(t, cookie, resp.Cookies()[0].Name)
			require.Negative(t, resp.Cookies()[0].MaxAge)
			require.False(t, b.signedIn())
		})
	}
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestEachAttemptIsNew(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	first, second := b.begin(p, "/"), b.begin(p, "/")
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		require.NotEmpty(t, first.Get(name))
		require.NotEqual(t, first.Get(name), second.Get(name), name)
	}
	require.Equal(t, http.StatusBadRequest, b.finish(first.Get("state")).StatusCode, "the second attempt replaced the first")
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestTheProviderRefuses(t *testing.T) {
	p := newStandIn(t)
	b, _, log := start(t, p)
	state := b.begin(p, "/").Get("state")
	resp := b.get("/auth/callback?error=access_denied&state=" + state)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Zero(t, p.exchanges.Load())

	// The stand-in puts the secret in its error text, and start's cleanup
	// checks that no log line holds it.
	state = b.begin(p, "/").Get("state")
	resp = b.get("/auth/callback?code=bad-code&state=" + state)
	require.Equal(t, http.StatusForbidden, resp.StatusCode)
	require.Contains(t, log.String(), "invalid_grant")
	require.NotContains(t, log.String(), "bad-code")
	require.NotContains(t, log.String(), state)
}

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestStartingNeedsNoProvider(t *testing.T) {
	p := newStandIn(t)
	b, _, _ := start(t, p)
	p.Close()
	require.False(t, b.signedIn())
	require.Equal(t, http.StatusBadGateway, b.get("/auth/login").StatusCode)
}

// A person keeps their ID when the file gives them another provider or another
// account. SemTeams restarts with the new file, and the old account is refused.
//
// spec: sign-in / A signed-in person is one graph entity
func TestAMovedPersonLeavesTheOldAccountBehind(t *testing.T) {
	one := newStandIn(t)
	b, _, _ := start(t, one)
	b.finish(b.begin(one, "/").Get("state"))
	require.True(t, b.signedIn())
	before := b.svc.EntityID(b.svc.settings.People[0])

	// restart runs SemTeams with a new file, and the browser keeps its cookies.
	restart := func(p *standIn, subject string) {
		next, _, _ := start(t, p)
		next.svc.settings.People[0].Subject = subject
		b.svc = next.svc
		require.False(t, b.signedIn(), "a session from before the restart must not work")
	}
	signIn := func(p *standIn, subject string) int {
		p.subject = subject
		return b.finish(b.begin(p, "/").Get("state")).StatusCode
	}

	restart(one, "2002") // another account at the same provider
	require.Equal(t, http.StatusForbidden, signIn(one, "1001"))
	require.False(t, b.signedIn())
	require.Equal(t, http.StatusSeeOther, signIn(one, "2002"))
	require.True(t, b.signedIn())

	two := newStandIn(t) // another provider, where somebody else has the old number
	restart(two, "3003")
	require.Equal(t, http.StatusForbidden, signIn(two, "1001"))
	require.Equal(t, http.StatusForbidden, signIn(two, "2002"))
	require.False(t, b.signedIn())
	require.Equal(t, http.StatusSeeOther, signIn(two, "3003"))
	require.True(t, b.signedIn())
	require.Equal(t, before, b.svc.EntityID(b.svc.settings.People[0]))
}
