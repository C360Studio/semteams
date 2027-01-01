package mock

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"html/template"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

// OIDCServer is a stand-in OpenID Connect provider for the sign-in journey. Its
// page lets the browser choose an account, and it signs its own ID tokens. It
// serves HTTPS with a certificate it makes at startup, which the backend trusts
// through SSL_CERT_FILE, so that no SemTeams setting relaxes a provider check.
type OIDCServer struct {
	issuer     string // the address the backend uses
	browserURL string // the address the browser uses
	key        *rsa.PrivateKey
	server     *http.Server

	mu    sync.Mutex
	codes map[string]oidcGrant
}

type oidcGrant struct {
	clientID, redirectURI, challenge, nonce, subject string
}

// oidcAccounts are the accounts on the provider's page: subject, then label.
var oidcAccounts = [][2]string{{"1001", "Ada"}, {"1002", "Ben"}, {"9999", "Someone else"}}

var oidcPage = template.Must(template.New("accounts").Parse(`<!doctype html>
<title>Stand-in provider</title>
<h1>Choose an account</h1>
{{range .}}<p><a href="{{.URL}}">{{.Label}}</a></p>
{{end}}`))

// NewOIDCServer writes the server's certificate to certFile and returns the
// server. host is its name on the backend's network.
func NewOIDCServer(host string, port int, browserURL, certFile string) (*OIDCServer, error) {
	certificate, certPEM, err := newServerCertificate(host)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(certFile, certPEM, 0o644); err != nil {
		return nil, fmt.Errorf("write the certificate: %w", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	s := &OIDCServer{
		issuer:     fmt.Sprintf("https://%s:%d", host, port),
		browserURL: browserURL,
		key:        key,
		codes:      make(map[string]oidcGrant),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", s.handleDiscovery)
	mux.HandleFunc("GET /keys", s.handleKeys)
	mux.HandleFunc("GET /authorize", s.handleAuthorize)
	mux.HandleFunc("GET /choose", s.handleChoose)
	mux.HandleFunc("POST /token", s.handleToken)
	s.server = &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{certificate}},
	}
	return s, nil
}

// Start listens, then serves in the background.
func (s *OIDCServer) Start() error {
	listener, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return err
	}
	go func() { _ = s.server.ServeTLS(listener, "", "") }()
	return nil
}

// Stop closes the server.
func (s *OIDCServer) Stop() error { return s.server.Close() }

// Issuer is the address that identifies the provider.
func (s *OIDCServer) Issuer() string { return s.issuer }

func newServerCertificate(host string) (tls.Certificate, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "SemTeams test provider"},
		DNSNames:     []string{host, "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

func (s *OIDCServer) handleDiscovery(w http.ResponseWriter, _ *http.Request) {
	writeOIDC(w, http.StatusOK, map[string]any{
		"issuer":                                s.issuer,
		"authorization_endpoint":                s.browserURL + "/authorize",
		"token_endpoint":                        s.issuer + "/token",
		"jwks_uri":                              s.issuer + "/keys",
		"id_token_signing_alg_values_supported": []string{"RS256"},
	})
}

func (s *OIDCServer) handleKeys(w http.ResponseWriter, _ *http.Request) {
	writeOIDC(w, http.StatusOK, map[string]any{"keys": []any{map[string]any{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
		"n": b64url(s.key.N.Bytes()), "e": b64url(big.NewInt(int64(s.key.E)).Bytes()),
	}}})
}

func (s *OIDCServer) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
		q.Get("state") == "" || q.Get("nonce") == "" || q.Get("scope") != "openid" {
		http.Error(w, "not an authorization code request with PKCE S256, a state, a nonce and only the openid scope", http.StatusBadRequest)
		return
	}
	type choice struct{ URL, Label string }
	var choices []choice
	for _, account := range oidcAccounts {
		q.Set("subject", account[0])
		choices = append(choices, choice{URL: "/choose?" + q.Encode(), Label: account[1]})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = oidcPage.Execute(w, choices)
}

func (s *OIDCServer) handleChoose(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Path != "/auth/callback" {
		http.Error(w, "unknown redirect_uri", http.StatusBadRequest)
		return
	}
	code := rand.Text()
	s.mu.Lock()
	s.codes[code] = oidcGrant{
		clientID: q.Get("client_id"), redirectURI: q.Get("redirect_uri"),
		challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), subject: q.Get("subject"),
	}
	s.mu.Unlock()
	back.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *OIDCServer) handleToken(w http.ResponseWriter, r *http.Request) {
	clientID, secret, ok := r.BasicAuth()
	if !ok {
		clientID, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	code := r.PostFormValue("code")
	s.mu.Lock()
	grant, known := s.codes[code]
	delete(s.codes, code) // a code works once
	s.mu.Unlock()
	verifier := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !known || secret == "" || clientID != grant.clientID ||
		r.PostFormValue("redirect_uri") != grant.redirectURI || b64url(verifier[:]) != grant.challenge {
		writeOIDC(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	now := time.Now()
	claims, err := json.Marshal(map[string]any{
		"iss": s.issuer, "sub": grant.subject, "aud": grant.clientID, "azp": grant.clientID,
		"nonce": grant.nonce, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	signed := b64url([]byte(`{"alg":"RS256","kid":"k1"}`)) + "." + b64url(claims)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, digest[:])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeOIDC(w, http.StatusOK, map[string]any{
		"access_token": "unused", "token_type": "Bearer", "id_token": signed + "." + b64url(signature),
	})
}

func b64url(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func writeOIDC(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
