// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"
)

// reviewedCommand is denied by name with an empty table; the arms below vary
// the table, the clock and the command around it.
const reviewedCommand = "cat /srv/.db_connection"

const beforeExpiry = "2026-12-01T00:00:00Z"

func commandHash(command string) string {
	sum := sha256.Sum256([]byte(command))
	return hex.EncodeToString(sum[:])
}

// secretTable swaps the table and the clock for one test.
func secretTable(t *testing.T, now string, table map[string]secretEntry) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatal(err)
	}
	oldTable, oldNow := secretAdmitted, secretNow
	t.Cleanup(func() { secretAdmitted, secretNow = oldTable, oldNow })
	secretAdmitted, secretNow = table, func() time.Time { return at }
}

func entryFor(key, expires string) map[string]secretEntry {
	return map[string]secretEntry{commandHash(key): {Doc: "0123456789ab", Block: 3, Expires: expires}}
}

func bashSecretCheck(t *testing.T, command string) string {
	t.Helper()
	return runGuard(t, cmdSecretCheckNoArgs, "1", bashPayload(t, command))
}

func TestSecretAllowNoEntryDeniesAndPrintsItsHash(t *testing.T) {
	secretTable(t, beforeExpiry, map[string]secretEntry{})
	deny, reason := decided(t, bashSecretCheck(t, reviewedCommand))
	if !deny {
		t.Fatal("a command with no entry was not denied")
	}
	if !strings.HasSuffix(reason, "\nsha256 of this command: "+commandHash(reviewedCommand)) {
		t.Errorf("the reason does not end with the command's hash: %q", reason)
	}
	if strings.Contains(reason, "expired") {
		t.Errorf("a command with no entry was told its entry expired: %q", reason)
	}
}

func TestSecretAllowExactEntryAdmitsWithAnAuditLine(t *testing.T) {
	secretTable(t, beforeExpiry, entryFor(reviewedCommand, "2026-12-19"))
	out := bashSecretCheck(t, reviewedCommand)
	// Exact key sets: any added field, a permission decision or the older
	// top-level decision among them, could turn the audit line into a grant.
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &top); err != nil {
		t.Fatalf("the admission is not output the runtime can parse: %v\n%s", err, out)
	}
	if len(top) != 1 || top["hookSpecificOutput"] == nil {
		t.Fatalf("the admission carries more than hookSpecificOutput: %s", out)
	}
	var inner map[string]string
	if err := json.Unmarshal(top["hookSpecificOutput"], &inner); err != nil {
		t.Fatalf("hookSpecificOutput is not two strings: %v\n%s", err, out)
	}
	if _, ok := inner["additionalContext"]; len(inner) != 2 || !ok {
		t.Fatalf("hookSpecificOutput carries more than hookEventName and additionalContext: %s", out)
	}
	if inner["hookEventName"] != preToolUseEvent {
		t.Errorf("event = %q, want %q", inner["hookEventName"], preToolUseEvent)
	}
	for _, want := range []string{commandHash(reviewedCommand), "doc=0123456789ab", "block=3", "expires=2026-12-19", ".db_connection"} {
		if !strings.Contains(inner["additionalContext"], want) {
			t.Errorf("the audit line lacks %q: %q", want, inner["additionalContext"])
		}
	}
}

func TestSecretAllowOneChangedByteDenies(t *testing.T) {
	for _, c := range []struct{ name, command string }{
		{"changed byte", "cat /sry/.db_connection"},
		{"appended newline", reviewedCommand + "\n"},
		{"appended space", reviewedCommand + " "},
		{"prepended space", " " + reviewedCommand},
	} {
		t.Run(c.name, func(t *testing.T) {
			secretTable(t, beforeExpiry, entryFor(reviewedCommand, "2026-12-19"))
			deny, reason := decided(t, bashSecretCheck(t, c.command))
			if !deny {
				t.Fatal("a command that differs from the entry by one byte was not denied")
			}
			if !strings.Contains(reason, commandHash(c.command)) {
				t.Errorf("the reason does not carry the changed command's hash: %q", reason)
			}
		})
	}
}

func TestSecretAllowExpiredEntryDenies(t *testing.T) {
	for _, c := range []struct {
		name, now string
		admitted  bool
	}{
		{"a second before the date", "2026-12-18T23:59:59Z", true},
		{"at the date", "2026-12-19T00:00:00Z", false},
		{"a day after", "2026-12-20T00:00:00Z", false},
		{"after in UTC, before in the local zone", "2026-12-18T20:00:00-05:00", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			secretTable(t, c.now, entryFor(reviewedCommand, "2026-12-19"))
			deny, reason := decided(t, bashSecretCheck(t, reviewedCommand))
			if deny == c.admitted {
				t.Fatalf("deny = %v at %s, want %v", deny, c.now, !c.admitted)
			}
			if deny && !strings.Contains(reason, "expired (2026-12-19)") {
				t.Errorf("the reason does not say the entry expired: %q", reason)
			}
		})
	}
}

func TestSecretAllowNoWildcardOrPrefixAdmits(t *testing.T) {
	hash := commandHash(reviewedCommand)
	for _, c := range []struct{ name, key string }{
		{"wildcard", "*"},
		{"empty key", ""},
		{"63-character prefix", hash[:63]},
		{"uppercase hex", strings.ToUpper(hash)},
	} {
		t.Run(c.name, func(t *testing.T) {
			secretTable(t, beforeExpiry, map[string]secretEntry{c.key: {Doc: "0123456789ab", Block: 3, Expires: "2026-12-19"}})
			if deny, _ := decided(t, bashSecretCheck(t, reviewedCommand)); !deny {
				t.Fatalf("a table keyed %q admitted the command", c.key)
			}
		})
	}
}

func TestSecretAllowNeverAdmitsAPathRead(t *testing.T) {
	for _, payload := range []string{
		`{"tool_name":"Read","tool_input":{"file_path":".env"}}`,
		`{"tool_name":"Grep","tool_input":{"pattern":"x","path":".env"}}`,
		`{"tool_name":"NotebookRead","tool_input":{"notebook_path":".env"}}`,
	} {
		t.Run(payload, func(t *testing.T) {
			secretTable(t, beforeExpiry, entryFor(".env", "2026-12-19"))
			deny, reason := decided(t, runGuard(t, cmdSecretCheckNoArgs, "1", payload))
			if !deny {
				t.Fatal("a path read was admitted by a table entry")
			}
			if strings.Contains(reason, "sha256 of this command") {
				t.Errorf("a path read was given a command hash: %q", reason)
			}
		})
	}
}

var (
	secretKeyShape = regexp.MustCompile(`^[0-9a-f]{64}$`)
	secretDocShape = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

func secretEntryFault(key string, e secretEntry) string {
	if !secretKeyShape.MatchString(key) {
		return "the key is not 64 lowercase hex characters"
	}
	if !secretDocShape.MatchString(e.Doc) {
		return "Doc is not 12 lowercase hex characters"
	}
	if e.Block < 1 {
		return "Block is not a positive number"
	}
	if _, err := time.Parse(time.DateOnly, e.Expires); err != nil {
		return "Expires is not a YYYY-MM-DD date"
	}
	return ""
}

func TestSecretAllowTableShape(t *testing.T) {
	for key, e := range secretAdmitted {
		if fault := secretEntryFault(key, e); fault != "" {
			t.Errorf("entry %.12s: %s", key, fault)
		}
	}
	good := commandHash(reviewedCommand)
	for _, c := range []struct {
		name, key string
		e         secretEntry
	}{
		{"short key", good[:63], secretEntry{"0123456789ab", 1, "2026-12-19"}},
		{"uppercase key", strings.ToUpper(good), secretEntry{"0123456789ab", 1, "2026-12-19"}},
		{"short card", good, secretEntry{"0123456789a", 1, "2026-12-19"}},
		{"zero block", good, secretEntry{"0123456789ab", 0, "2026-12-19"}},
		{"bad date", good, secretEntry{"0123456789ab", 1, "2026-02-30"}},
	} {
		if secretEntryFault(c.key, c.e) == "" {
			t.Errorf("the shape check accepted a %s", c.name)
		}
	}
	if fault := secretEntryFault(good, secretEntry{"0123456789ab", 1, "2026-12-19"}); fault != "" {
		t.Errorf("the shape check refused a valid entry: %s", fault)
	}
}

func TestSecretAllowLongCommandLastByteDenies(t *testing.T) {
	long := reviewedCommand + "\n" + strings.Repeat("printf '%s\\n' line\n", 4096) + "true"
	if len(long) < 64<<10 {
		t.Fatalf("the long command is only %d bytes", len(long))
	}
	secretTable(t, beforeExpiry, entryFor(long, "2026-12-19"))
	if deny, _ := decided(t, bashSecretCheck(t, long)); deny {
		t.Fatal("the exact long command was denied")
	}
	if deny, _ := decided(t, bashSecretCheck(t, long[:len(long)-1]+"x")); !deny {
		t.Fatal("the long command with its last byte changed was admitted")
	}
}
