package teamhint

import (
	"regexp"
	"testing"
)

// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestHintContent(t *testing.T) {
	withDefault := New("status", "status", "help", "report on everything", nil)
	without := New("autoresearch", "optimize", "help", "", nil)
	for _, tc := range []struct {
		name    string
		command *Command
		input   string
		want    string // "" when the input does not match the command
	}{
		{"bare command uses the default", withDefault, "/status", "@status report on everything"},
		{"trailing space uses the default", withDefault, "/status  ", "@status report on everything"},
		{"a request is kept", withDefault, "/status semteams", "@status semteams"},
		{"a request may span lines", withDefault, "/status what\nchanged?", "@status what\nchanged?"},
		{"a longer name is another command", withDefault, "/statuses", ""},
		{"no default, bare", without, "/autoresearch", ""},
		{"an alias uses its team", without, "/autoresearch x", "@optimize x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := regexp.MustCompile(tc.command.Config().Pattern).FindStringSubmatch(tc.input)
			got := ""
			if groups != nil {
				got = tc.command.hintedContent(groups[1:])
			}
			if got != tc.want {
				t.Errorf("%q became %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
