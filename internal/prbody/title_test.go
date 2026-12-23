// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package prbody

import (
	"strings"
	"testing"
)

// TestWarnOfATitle: a merge commit carries the title into its message, and GitHub
// resolves a closing keyword in a commit message once that commit reaches the
// default branch. A pull request known to go into another branch is silent, title
// included; where the base is not known the title is named.
func TestWarnOfATitle(t *testing.T) {
	const title = "in a pull request title"
	cases := []struct {
		name    string
		cwd     string
		command string
		warn    bool
		want    string
	}{
		{"--title", "", `gh pr create --base main --title "Keep Plaid's category on attested rows (Fixes #1582)" --body "Refs #1582"`, true, title},
		{"-t", "", `gh pr create --base main -t "fix(parser): closes #7" --body "Refs #7"`, true, title},
		{"--title=, glued", "", `gh pr create --base main --title="Resolves #7" --body "Refs #7"`, true, title},
		{"owner/repo reference", "", `gh pr create --base main --title "fixes LetA-Tech/mcfo-findata#7"`, true, "GitHub closes LetA-Tech/mcfo-findata#7"},
		{"second --title", "", `gh pr create --base main --title "draft" --title "Fixes #7"`, true, title},
		{"pr edit, no --base", "", `gh pr edit 12 --title "Fixes #7"`, true, title},
		{"pr new is create", "", `gh pr new --base main --title "Fixes #7" --body "Refs #7"`, true, title},
		{"into main", "", `gh pr create --base main --title "Fixes #7" --body "Refs #7"`, true, title},
		{"no --base", "", `gh pr create --title "Fixes #7" --body "Refs #7"`, true, title},
		// GitHub reads a negated keyword as a close.
		{"negated", "", `gh pr create --base main --title "Does not close #7"`, true, title},

		// The whole-proof declaration keeps the keyword only where the merge
		// itself lands on the default branch.
		{"whole proof into main", "", `gh pr create --base main --title "Fix the README typo (fixes #7)" --body "The diff is the whole proof."`, false, ""},
		{"whole proof, no --base", "", `gh pr create --title "Fixes #7" --body "The diff is the whole proof."`, false, ""},
		{"whole proof, pr edit --base main", "", `gh pr edit 12 --base main --title "Fixes #7" --body "The diff is the whole proof."`, false, ""},
		{"whole proof, pr edit with no --base", "", `gh pr edit 12 --title "Fixes #7" --body "The diff is the whole proof."`, true, title},
		{"default unreadable", nowhere, `gh pr create --base main --title "Fixes #7"`, true, title},
		{"whole proof beside another pull request", "", "gh pr create --base main --title \"Promote dev (fixes #1611)\" --body \"- #1612\n\nThe diff is the whole proof.\"", true, title},
		{"another pull request in the title", "", `gh pr create --base main --title "Fixes #7 (#1612)" --body "The diff is the whole proof."`, true, title},
		{"title's own reference named in the body", "", `gh pr create --base main --title "Fixes #7" --body "Refs #7. The diff is the whole proof."`, false, ""},
		{"proof claimed only in the title", "", `gh pr create --base main --title "Fixes #7: the diff is the whole proof" --body "Refs #7"`, true, title},
		{"proof claimed in a body gh does not send", "", `gh pr create --base main --title "Fixes #7" --body "The diff is the whole proof." --body "Promote dev: #1612 #1613"`, true, title},
		{"whole proof, default unreadable", nowhere, `gh pr create --base main --title "Fixes #7" --body "The diff is the whole proof."`, true, title},

		// Nothing declared.
		{"refs", "", `gh pr create --base main --title "fix(parser): one lexer (Refs #7)" --body "Refs #7"`, false, ""},
		// A commit message is not Markdown: nothing in it is a quotation.
		{"code span", "", "gh pr create --base main --title \"docs: say `Fixes #7` closes at promotion\" --body \"Refs #7\"", true, title},
		{"blockquote marker", "", `gh pr create --base main --title "> Fixes #7"`, true, title},
		{"fence marker", "", "gh pr create --base main --title '```Fixes #7'", true, title},
		{"not a keyword", "", `gh pr create --base main --title "fixing #7 for the parser"`, false, ""},
		{"a body value is not a flag", "", `gh pr create --base main --body -t "Fixes #7"`, false, ""},
		{"pr view", "", `gh pr view 12 --json title --jq '.title' | grep "Fixes #7"`, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cwd := c.cwd
			if cwd == "" {
				cwd = t.TempDir()
			}
			warning := Warn(payload(t, cwd, "Bash", c.command), stub)
			if (warning != "") != c.warn {
				t.Fatalf("warned=%v, want %v\ncommand: %s\nwarning: %s", warning != "", c.warn, c.command, warning)
			}
			if into := strings.Replace(c.command, "--base main", "--base dev", 1); into != c.command && c.cwd != nowhere {
				if w := Warn(payload(t, cwd, "Bash", into), stub); w != "" {
					t.Errorf("a pull request into dev was warned about:\ncommand: %s\nwarning: %s", into, w)
				}
			}
			if !c.warn {
				return
			}
			for _, want := range []string{c.want, "\"Refs "} {
				if !strings.Contains(warning, want) {
					t.Errorf("the warning does not say %q:\n%s", want, warning)
				}
			}
		})
	}
}

// TestNewIsCreate: gh pr new and gh issue new are gh's aliases of create, so
// a body they hand GitHub is read as create's is, by both readers.
func TestNewIsCreate(t *testing.T) {
	if r := Warn(payload(t, t.TempDir(), "Bash", `gh pr new --base main --body "Closes #7"`), stub); !strings.Contains(r, "into main, the default branch: GitHub closes #7") {
		t.Errorf("gh pr new body into main not named as create's is: %q", r)
	}
	for _, cmd := range []string{`gh pr new --body x`, `gh issue new --body x`} {
		calls := Publishing(cmd, "/repo")
		if len(calls) != 1 || calls[0].Verb != "create" || len(calls[0].Bodies) != 1 {
			t.Errorf("%s: Publishing = %+v, want one create call carrying its body", cmd, calls)
		}
	}
}
