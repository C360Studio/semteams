package signin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
)

// attemptLifetime is how long a person has to finish at the provider.
const attemptLifetime = 10 * time.Minute

// maxSealed keeps the attempt's cookie under the 4096 bytes that browsers
// accept, with its name and attributes.
const maxSealed = 3900

// attempt is one sign-in in progress. It lives only in the browser's cookie,
// so people who never finish use no memory here.
type attempt struct {
	State    string    `json:"state"`
	Nonce    string    `json:"nonce"`
	Verifier string    `json:"verifier"`
	ReturnTo string    `json:"return_to"`
	Expires  time.Time `json:"expires"`
}

var errAttempt = errors.New("the sign-in attempt is missing, changed or too old")

// attemptKey signs attempts. It is made at startup, so a restart ends the
// attempts in progress and the operator has no key to keep.
type attemptKey []byte

func (k attemptKey) sign(payload string) []byte {
	mac := hmac.New(sha256.New, k)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

// seal returns the cookie's value. With a return address that makes it too long
// for a browser to keep, the person goes to the start page instead.
func (k attemptKey) seal(a attempt) (string, error) {
	data, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	sealed := payload + "." + base64.RawURLEncoding.EncodeToString(k.sign(payload))
	if len(sealed) > maxSealed && a.ReturnTo != "/" {
		a.ReturnTo = "/"
		return k.seal(a)
	}
	return sealed, nil
}

func (k attemptKey) open(value string, now time.Time) (attempt, error) {
	payload, signature, ok := strings.Cut(value, ".")
	if !ok {
		return attempt{}, errAttempt
	}
	mac, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(mac, k.sign(payload)) {
		return attempt{}, errAttempt
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return attempt{}, errAttempt
	}
	var a attempt
	if err := json.Unmarshal(data, &a); err != nil {
		return attempt{}, errAttempt
	}
	if !now.Before(a.Expires) {
		return attempt{}, errAttempt
	}
	return a, nil
}

// returnPath keeps a return address only when it is a path on this site.
// Browsers read a backslash as a slash, so "/\host" would leave the site. A
// sign-in route would send the person round again.
func returnPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.Contains(raw, `\`) || strings.HasPrefix(u.Path, "/auth/") {
		return "/"
	}
	return raw
}

// randomToken returns 256 random bits as text. crypto/rand.Read never fails.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
