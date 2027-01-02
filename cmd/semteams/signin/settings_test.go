package signin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const testSecret = "stand-in-client-secret"

// writeFile writes content to a temporary file and returns its path.
func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// signInFile is a valid file with two people. edit changes the decoded document.
func signInFile(t *testing.T, edit func(doc, first map[string]any)) string {
	t.Helper()
	first := map[string]any{"id": "ada", "name": "Ada", "issuer": "https://id.example.net", "subject": "1001", "all_programs": "admin"}
	doc := map[string]any{
		"public_url": "https://semteams.example.net", "issuer": "https://id.example.net", "client_id": "semteams-client",
		"people": []any{first, map[string]any{
			"id": "ben", "name": "Ben", "issuer": "https://id.example.net", "subject": "1002",
			"programs": map[string]any{"alpha": "read"},
		}},
	}
	if edit != nil {
		edit(doc, first)
	}
	data, err := json.Marshal(doc)
	require.NoError(t, err)
	return writeFile(t, string(data))
}

func portfolioFile(t *testing.T, programs ...string) string {
	t.Helper()
	var items []string
	for _, id := range programs {
		items = append(items, fmt.Sprintf(`{"id":%q,"name":"P","projects":[]}`, id))
	}
	return writeFile(t, `{"programs":[`+strings.Join(items, ",")+`]}`)
}

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestLoadNeedsAChoice(t *testing.T) {
	_, err := Load("", testSecret, "")
	require.ErrorContains(t, err, "SEMTEAMS_SIGN_IN")
	require.ErrorContains(t, err, "sign-in file")
	require.ErrorContains(t, err, `"off"`)

	s, err := Load("off", "", "")
	require.NoError(t, err)
	require.True(t, s.Off)
}

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestLoadAcceptsAValidFile(t *testing.T) {
	s, err := Load(signInFile(t, nil), testSecret, portfolioFile(t, "alpha"))
	require.NoError(t, err)
	require.False(t, s.Off)
	require.Equal(t, "https://semteams.example.net", s.PublicURL)
	require.Equal(t, RoleAdmin, s.People[0].AllPrograms)
	require.Equal(t, map[string]Role{"alpha": RoleRead}, s.People[1].Programs)
	require.Equal(t, Role(""), s.People[1].AllPrograms)

	// An empty list is how the first operator finds their account number, and
	// localhost may use http.
	_, err = Load(signInFile(t, func(doc, _ map[string]any) {
		doc["people"], doc["public_url"] = []any{}, "http://localhost:3100"
	}), testSecret, "")
	require.NoError(t, err)
}

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestLoadRefusesAFileThatCannotBeTrusted(t *testing.T) {
	person := func(key string, value any) func(doc, first map[string]any) {
		return func(_, first map[string]any) { first[key] = value }
	}
	document := func(key string, value any) func(doc, first map[string]any) {
		return func(doc, _ map[string]any) { doc[key] = value }
	}
	cases := map[string]struct {
		edit func(doc, first map[string]any)
		want string
	}{
		"unknown field":              {document("issuers", "x"), "issuers"},
		"unknown person field":       {person("email", "a@example.net"), "email"},
		"duplicate id":               {person("id", "ben"), `"ben" is listed twice`},
		"duplicate account":          {person("subject", "1002"), "account is listed twice"},
		"id with a dot":              {person("id", "a.da"), "lower-case words"},
		"id of the built-in person":  {person("id", "local-operator"), "sign-in is off"},
		"no name":                    {person("name", " "), "name is required"},
		"another issuer":             {person("issuer", "https://other.example.net"), "not the configured issuer"},
		"no subject":                 {person("subject", ""), "subject is required"},
		"space round the subject":    {person("subject", "1001 "), "subject is required"},
		"unknown role":               {person("all_programs", "owner"), `"owner"`},
		"unknown role on a program":  {person("programs", map[string]any{"alpha": "owner"}), `"owner"`},
		"no role":                    {person("all_programs", ""), "give a role"},
		"unknown program":            {person("programs", map[string]any{"alhpa": "read"}), `"alhpa"`},
		"all programs as a program":  {person("programs", map[string]any{"*": "admin"}), `"*"`},
		"http issuer":                {document("issuer", "http://id.example.net"), "https"},
		"http localhost issuer":      {document("issuer", "http://localhost:9000"), "https"},
		"http public address":        {document("public_url", "http://semteams.example.net"), "https"},
		"public address with a path": {document("public_url", "https://semteams.example.net/app"), "no path"},
		"localhost look-alike":       {document("public_url", "http://localhost.example.net"), "https"},
		"no client":                  {document("client_id", ""), "client_id"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(signInFile(t, tc.edit), testSecret, portfolioFile(t, "alpha"))
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), testSecret)
		})
	}

	t.Run("missing file", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "none.json"), testSecret, "")
		require.ErrorContains(t, err, "none.json")
	})
	t.Run("data after the document", func(t *testing.T) {
		_, err := Load(writeFile(t, `{} {}`), testSecret, "")
		require.ErrorContains(t, err, "after the document")
	})
	t.Run("no secret", func(t *testing.T) {
		_, err := Load(signInFile(t, nil), " ", portfolioFile(t, "alpha"))
		require.ErrorContains(t, err, "SEMTEAMS_OIDC_CLIENT_SECRET")
	})
	t.Run("named program and no portfolio", func(t *testing.T) {
		_, err := Load(signInFile(t, nil), testSecret, "")
		require.ErrorContains(t, err, "SEMTEAMS_PORTFOLIO_PATH")
	})
}

// A program can have any id, so neither spelling may stand for all programs.
//
// spec: sign-in / Every backend request has a verified person and role
func TestAProgramIDNeverGrantsAllPrograms(t *testing.T) {
	for _, id := range []string{"*", "all_programs"} {
		s, err := Load(signInFile(t, func(doc, first map[string]any) {
			delete(first, "all_programs")
			first["programs"] = map[string]any{id: "admin"}
			doc["people"] = []any{first}
		}), testSecret, portfolioFile(t, id))
		require.NoError(t, err)
		require.Equal(t, Role(""), s.People[0].AllPrograms, id)
		require.Equal(t, map[string]Role{id: RoleAdmin}, s.People[0].Programs)
	}
}
