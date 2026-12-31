package natstest

import "testing"

// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestParsePublish(t *testing.T) {
	for _, tc := range []struct {
		line, subject string
		size          int
	}{
		{"PUB $JS.API.STREAM.INFO.KV_PERSONAS _INBOX.a.b 0\r\n", "$JS.API.STREAM.INFO.KV_PERSONAS", 0},
		{"HPUB a.b _INBOX.c 12 17\r\n", "a.b", 17},
		{"PUB a.b 5\r\n", "", 5},
		{"HPUB a.b 12 17\r\n", "", 17},
		{"SUB _INBOX.a.* 1\r\n", "", -1},
		{"PING\r\n", "", -1},
	} {
		if subject, size := parsePublish(tc.line); subject != tc.subject || size != tc.size {
			t.Errorf("parsePublish(%q) = %q, %d; want %q, %d", tc.line, subject, size, tc.subject, tc.size)
		}
	}
}
