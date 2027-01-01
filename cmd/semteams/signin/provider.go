package signin

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// providerTimeout bounds one request to the provider.
const providerTimeout = 10 * time.Second

// provider is the discovered OpenID Connect provider.
type provider struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// httpsOnly returns a copy of client that bounds each request and follows no
// redirect away from HTTPS.
func httpsOnly(client *http.Client) *http.Client {
	c := *client
	c.Timeout = providerTimeout
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("the provider redirected to %s, which is not https", req.URL.Host)
		}
		if len(via) >= 5 {
			return errors.New("the provider redirected too many times")
		}
		return nil
	}
	return &c
}

// discover reads the provider's metadata. Every address that SemTeams or the
// browser will use must be HTTPS, with no exception for localhost.
func (s *Service) discover(ctx context.Context) (*provider, error) {
	discovered, err := oidc.NewProvider(oidc.ClientContext(ctx, s.client), s.settings.Issuer)
	if err != nil {
		return nil, fmt.Errorf("read the provider's metadata: %w", err)
	}
	var metadata struct {
		KeysURL string `json:"jwks_uri"`
	}
	if err := discovered.Claims(&metadata); err != nil {
		return nil, fmt.Errorf("read the provider's metadata: %w", err)
	}
	endpoint := discovered.Endpoint()
	for name, address := range map[string]string{
		"authorization_endpoint": endpoint.AuthURL,
		"token_endpoint":         endpoint.TokenURL,
		"jwks_uri":               metadata.KeysURL,
	} {
		if u, err := url.Parse(address); err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, fmt.Errorf("the provider's %s %q is not an https address", name, address)
		}
	}
	return &provider{
		oauth: oauth2.Config{
			ClientID:     s.settings.ClientID,
			ClientSecret: s.settings.clientSecret,
			Endpoint:     endpoint,
			RedirectURL:  s.settings.PublicURL + callbackPath,
			Scopes:       []string{oidc.ScopeOpenID},
		},
		verifier: discovered.Verifier(&oidc.Config{ClientID: s.settings.ClientID, Now: s.now}),
	}, nil
}

// account exchanges the code and returns the verified issuer and subject.
func (s *Service) account(ctx context.Context, p *provider, code string, a attempt) (issuer, subject string, err error) {
	ctx = oidc.ClientContext(ctx, s.client)
	token, err := p.oauth.Exchange(ctx, code, oauth2.VerifierOption(a.Verifier))
	if err != nil {
		// A provider's reply body can hold anything, so only its error code is kept.
		if refused := new(oauth2.RetrieveError); errors.As(err, &refused) {
			return "", "", fmt.Errorf("the provider refused the code: %q", refused.ErrorCode)
		}
		return "", "", fmt.Errorf("exchange the code: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	if raw == "" {
		return "", "", errors.New("the provider sent no ID token")
	}
	idToken, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return "", "", err
	}
	if err := s.checkToken(idToken, a.Nonce); err != nil {
		return "", "", err
	}
	return idToken.Issuer, idToken.Subject, nil
}

// checkToken adds what go-oidc's Verify leaves out (oidc/verify.go at v3.22.0):
// it accepts our client as one audience of several, leaves the authorized party
// and the nonce to the caller, and accepts one issuer spelling without https.
func (s *Service) checkToken(t *oidc.IDToken, nonce string) error {
	if t.Issuer != s.settings.Issuer {
		return fmt.Errorf("the ID token's issuer %q is not the configured one", t.Issuer)
	}
	if t.Subject == "" {
		return errors.New("the ID token has no subject")
	}
	if len(t.Audience) != 1 || t.Audience[0] != s.settings.ClientID {
		return fmt.Errorf("the ID token is for %q, not only for this client", t.Audience)
	}
	var claims struct {
		AuthorizedParty json.RawMessage `json:"azp"` // keeps null apart from absent
	}
	if err := t.Claims(&claims); err != nil {
		return fmt.Errorf("read the ID token: %w", err)
	}
	if claims.AuthorizedParty != nil {
		var party *string
		if err := json.Unmarshal(claims.AuthorizedParty, &party); err != nil || party == nil || *party != s.settings.ClientID {
			return fmt.Errorf("the ID token was issued to %s, not to this client", claims.AuthorizedParty)
		}
	}
	if subtle.ConstantTimeCompare([]byte(t.Nonce), []byte(nonce)) != 1 {
		return errors.New("the ID token belongs to another sign-in attempt")
	}
	return nil
}
