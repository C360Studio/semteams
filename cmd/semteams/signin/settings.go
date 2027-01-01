// Package signin signs people in to SemTeams through a standard OpenID Connect
// provider, and holds their sessions.
//
// The operator lists who may sign in, and with which role, in a file outside
// the repository. It is not part of the flow configuration: that is stored in
// NATS, and the stored copy wins over the file, so a person who was removed
// from the file could keep their access.
package signin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/c360studio/semteams/cmd/semteams/portfolio"
)

const (
	// EnvSignIn names the sign-in file, or is Off.
	EnvSignIn = "SEMTEAMS_SIGN_IN"
	// EnvClientSecret holds the OpenID Connect client secret. It is the only
	// place the secret is read from.
	EnvClientSecret = "SEMTEAMS_OIDC_CLIENT_SECRET"
	// Off is the EnvSignIn value that runs SemTeams without sign-in.
	Off = "off"

	// LocalOperatorID is the person everyone is when sign-in is off. A sign-in
	// file may not use it, or a listed person would inherit those runs.
	LocalOperatorID = "local-operator"
)

// Role is what a person may do. Each role includes the one before it.
type Role string

// The roles, from least to most.
const (
	RoleRead  Role = "read"
	RoleWrite Role = "write"
	RoleAdmin Role = "admin"
)

var roleRank = map[Role]int{RoleRead: 1, RoleWrite: 2, RoleAdmin: 3}

func (r Role) valid() bool { return roleRank[r] > 0 }

// includes reports whether r is need or a higher role. No role includes none.
func (r Role) includes(need Role) bool { return r.valid() && roleRank[r] >= roleRank[need] }

// Person is one listed person. ID is chosen by the operator and stays the same
// when the person's account or provider changes.
type Person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
	// AllPrograms is the role on everything, runs and the graph included. It is
	// separate from Programs so that no program id can grant it.
	AllPrograms Role            `json:"all_programs,omitempty"`
	Programs    map[string]Role `json:"programs,omitempty"`
}

// Settings is a checked sign-in configuration.
type Settings struct {
	// Off is true when the operator switched sign-in off. People then holds only
	// the built-in local operator, and nothing else is set.
	Off bool `json:"-"`

	PublicURL string   `json:"public_url"`
	Issuer    string   `json:"issuer"`
	ClientID  string   `json:"client_id"`
	People    []Person `json:"people"`

	clientSecret string
}

// personIDPattern keeps an id usable as the last segment of an entity ID.
var personIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Load checks the value of EnvSignIn and, unless it is Off, the file it names.
// portfolioPath is the configured portfolio document; it is read only when the
// file grants a role on a named program. No error contains the secret.
func Load(value, clientSecret, portfolioPath string) (*Settings, error) {
	switch value {
	case "":
		return nil, fmt.Errorf("%s is not set: set it to the path of a sign-in file, or to %q to run without sign-in", EnvSignIn, Off)
	case Off:
		return &Settings{Off: true, People: []Person{
			{ID: LocalOperatorID, Name: "Local operator", AllPrograms: RoleAdmin},
		}}, nil
	}
	data, err := os.ReadFile(value)
	if err != nil {
		return nil, fmt.Errorf("%s: read sign-in file: %w", EnvSignIn, err)
	}
	s, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("sign-in file %s: %w", value, err)
	}
	if err := s.checkPrograms(portfolioPath); err != nil {
		return nil, fmt.Errorf("sign-in file %s: %w", value, err)
	}
	if strings.TrimSpace(clientSecret) == "" {
		return nil, fmt.Errorf("%s is not set: sign-in needs the provider's client secret", EnvClientSecret)
	}
	s.clientSecret = clientSecret
	return s, nil
}

func parse(data []byte) (*Settings, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Settings
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("decode JSON: %w", err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("decode JSON: unexpected data after the document")
	}
	if err := checkPublicURL(s.PublicURL); err != nil {
		return nil, err
	}
	if err := checkIssuer(s.Issuer); err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.ClientID) == "" {
		return nil, errors.New("client_id is required")
	}
	if err := checkPeople(s.People, s.Issuer); err != nil {
		return nil, err
	}
	return &s, nil
}

// checkPublicURL accepts an origin only: the browser's address for SemTeams,
// with no path, because the callback path is fixed.
func checkPublicURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || raw != u.Scheme+"://"+u.Host {
		return fmt.Errorf("public_url %q must be an address with no path, such as https://semteams.example.net", raw)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "localhost") {
		return fmt.Errorf("public_url %q must use https (http is accepted only for localhost)", raw)
	}
	return nil
}

func checkIssuer(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("issuer %q must be an https address with no query or fragment", raw)
	}
	return nil
}

func checkPeople(people []Person, issuer string) error {
	ids := make(map[string]bool, len(people))
	subjects := make(map[string]bool, len(people))
	for i, p := range people {
		at := fmt.Sprintf("people[%d]", i)
		switch {
		case !personIDPattern.MatchString(p.ID):
			return fmt.Errorf("%s: id %q must be lower-case words joined by hyphens", at, p.ID)
		case p.ID == LocalOperatorID:
			return fmt.Errorf("%s: id %q is the person used when sign-in is off", at, p.ID)
		case ids[p.ID]:
			return fmt.Errorf("%s: id %q is listed twice", at, p.ID)
		case strings.TrimSpace(p.Name) == "":
			return fmt.Errorf("%s (%s): name is required", at, p.ID)
		case p.Issuer != issuer:
			return fmt.Errorf("%s (%s): issuer %q is not the configured issuer %q", at, p.ID, p.Issuer, issuer)
		case p.Subject == "" || p.Subject != strings.TrimSpace(p.Subject):
			return fmt.Errorf("%s (%s): subject is required, with no space around it", at, p.ID)
		case subjects[p.Subject]:
			return fmt.Errorf("%s (%s): this account is listed twice", at, p.ID)
		case p.AllPrograms == "" && len(p.Programs) == 0:
			return fmt.Errorf("%s (%s): give a role in all_programs or programs", at, p.ID)
		case p.AllPrograms != "" && !p.AllPrograms.valid():
			return fmt.Errorf("%s (%s): all_programs %q is not read, write or admin", at, p.ID, p.AllPrograms)
		}
		for program, role := range p.Programs {
			if !role.valid() {
				return fmt.Errorf("%s (%s): role %q on program %q is not read, write or admin", at, p.ID, role, program)
			}
		}
		ids[p.ID], subjects[p.Subject] = true, true
	}
	return nil
}

// checkPrograms refuses a role on a program that the portfolio does not have: a
// misspelled id would otherwise grant nothing and say nothing.
func (s *Settings) checkPrograms(portfolioPath string) error {
	var known map[string]bool
	for _, p := range s.People {
		for program := range p.Programs {
			if known == nil {
				doc, err := portfolio.LoadFile(portfolioPath)
				if err != nil {
					return fmt.Errorf("%s has a role on program %q, which needs the portfolio (SEMTEAMS_PORTFOLIO_PATH): %w", p.ID, program, err)
				}
				known = make(map[string]bool, len(doc.Programs))
				for _, prog := range doc.Programs {
					known[prog.ID] = true
				}
			}
			if !known[program] {
				return fmt.Errorf("%s has a role on program %q, which is not in the portfolio", p.ID, program)
			}
		}
	}
	return nil
}

// person finds who an account belongs to. The pair is the only key: a name or
// an email never decides who someone is.
func (s *Settings) person(issuer, subject string) (Person, bool) {
	for _, p := range s.People {
		if p.Issuer == issuer && p.Subject == subject {
			return p, true
		}
	}
	return Person{}, false
}
