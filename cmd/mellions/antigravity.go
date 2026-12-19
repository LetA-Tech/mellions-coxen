// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/assignment"
	"github.com/LetA-Tech/mellions-coxen/internal/prbody"
	"github.com/LetA-Tech/mellions-coxen/internal/presence"
	"github.com/LetA-Tech/mellions-coxen/internal/secretread"
	"github.com/LetA-Tech/mellions-coxen/internal/sharedtree"
)

// antigravityEvent is the camelCase protojson payload Antigravity writes to
// hook stdin across SessionStart, PreInvocation, and PreToolUse.
type antigravityEvent struct {
	ConversationID        string   `json:"conversationId"`
	WorkspacePaths        []string `json:"workspacePaths"`
	TranscriptPath        string   `json:"transcriptPath"`
	ArtifactDirectoryPath string   `json:"artifactDirectoryPath"`
	ModelName             string   `json:"modelName"`
	LastUserInput         string   `json:"lastUserInput"`
	HookEventName         string   `json:"hookEventName"`
	Cwd                   string   `json:"cwd"`
	InvocationNum         int      `json:"invocationNum"`
	InitialNumSteps       int      `json:"initialNumSteps"`
	StepIdx               int      `json:"stepIdx"`
	ToolCall              struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"toolCall"`
}

type antigravityInjectStep struct {
	SystemMessage struct {
		SystemMessage string `json:"systemMessage"`
	} `json:"systemMessage"`
}

type antigravityInjectResult struct {
	InjectSteps []antigravityInjectStep `json:"injectSteps,omitempty"`
}

type antigravityToolResult struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

func makeSystemStep(text string) antigravityInjectStep {
	var s antigravityInjectStep
	s.SystemMessage.SystemMessage = text
	return s
}

func writeAntigravityJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func antigravityHere(ev antigravityEvent) string {
	if d := strings.TrimSpace(ev.Cwd); d != "" {
		return d
	}
	for _, p := range ev.WorkspacePaths {
		if d := strings.TrimSpace(p); d != "" {
			return d
		}
	}
	return ""
}

// antigravityPluginRoot locates the plugin root from PLUGIN_ROOT, falling back
// to the hook process working directory when it holds agents/mellions.md
// (Antigravity launches hooks with cwd set to the directory containing
// hooks.json).
func antigravityPluginRoot() string {
	if d := strings.TrimSpace(os.Getenv("PLUGIN_ROOT")); d != "" {
		return d
	}
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, "agents", "mellions.md")); err == nil {
			return wd
		}
	}
	return ""
}

// cmdAntigravityHook adapts Antigravity's native camelCase protojson hook
// lifecycle (SessionStart, PreInvocation, PreToolUse) onto Mellions' existing
// identity, workflow, awareness, presence, and PreToolUse guards.
func cmdAntigravityHook(ctx context.Context, args []string) error {
	fs := newFlagSet("antigravity-hook", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	cfgPath := fs.String("config", "", "config file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("antigravity-hook: pass one event: SessionStart, PreInvocation, or PreToolUse")
	}
	event := fs.Arg(0)
	switch event {
	case "SessionStart":
		return antigravitySessionStart(*cfgPath, os.Stdin, os.Stdout)
	case "PreInvocation":
		return antigravityPreInvocation(*cfgPath, os.Stdin, os.Stdout)
	case preToolUseEvent:
		return antigravityPreToolUse(ctx, *cfgPath, os.Stdin, os.Stdout)
	default:
		return fmt.Errorf("antigravity-hook: unknown event %q (want SessionStart, PreInvocation, or PreToolUse)", event)
	}
}

func antigravitySessionStart(cfgPath string, in *os.File, out io.Writer) error {
	var ev antigravityEvent
	if raw, err := readPayload(in); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &ev)
	}
	var res antigravityInjectResult
	root := antigravityPluginRoot()
	identity := readPluginDoc(root, filepath.Join("agents", "mellions.md"),
		"# Who you are\n\nYour identity, not a role assigned for this session. It does not change with\nwho you work for or what you are working on.\n\n",
		"IDENTITY NOT FOUND: agents/mellions.md is missing, so this installation is partial.\nReinstall with `mellions install -runtime antigravity` before doing delegated work.")
	res.InjectSteps = append(res.InjectSteps, makeSystemStep(identity))

	workflow := readPluginDoc(root, filepath.Join("config", "session-workflow.md"), "",
		"WORKFLOW NOT FOUND: config/session-workflow.md is missing; reinstall with `mellions install -runtime antigravity`.")
	res.InjectSteps = append(res.InjectSteps, makeSystemStep(workflow))

	if cfg, err := loadConfig(cfgPath); err == nil {
		here := antigravityHere(ev)
		me := strings.TrimSpace(ev.ConversationID)
		if me != "" {
			registerHere(cfg, "antigravity", me, here, os.Getppid())
		}
		if as, err := assignment.NewStore(cfg.assignmentsRoot()); err == nil {
			var b strings.Builder
			mine := presence.SelfPID()
			if err := continueBriefTo(&b, as, repoOf(here), heldNow(cfg.presences().Live(), me, mine), me, presence.YouAre("antigravity", me, mine)); err == nil {
				if brief := strings.TrimSpace(b.String()); brief != "" {
					res.InjectSteps = append(res.InjectSteps, makeSystemStep(
						"# Work in flight\n\nEvery line was true when written; `mellions continue` compares it with now.\n\n"+brief))
				} else {
					res.InjectSteps = append(res.InjectSteps, makeSystemStep(
						"Nothing is in flight on this installation. Choosing what to do is the work at this\nmoment: `mellions survey` collects what needs attention across the estate."))
				}
			}
		}
		if os.Getenv("MELLIONS_DEADLINE") == "" {
			var db strings.Builder
			if err := reportDigest(cfg, true, time.Now(), &db); err == nil {
				if digest := strings.TrimSpace(db.String()); digest != "" {
					res.InjectSteps = append(res.InjectSteps, makeSystemStep(digest))
				}
			}
		}
	}
	return writeAntigravityJSON(out, res)
}

func readPluginDoc(root, rel, prefix, missing string) string {
	if root == "" {
		return missing
	}
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return missing
	}
	return prefix + string(raw)
}

func antigravityPreInvocation(cfgPath string, in *os.File, out io.Writer) error {
	raw, err := readPayload(in)
	if err != nil || len(raw) == 0 {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	var ev antigravityEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	// PreInvocation runs before every model call within a turn; gate turn-level
	// awareness on invocationNum == 0 so follow-up tool calls do not repeat it.
	if ev.InvocationNum != 0 {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	here := antigravityHere(ev)
	if here == "" {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	text := stateOutput(cfg, here, strings.TrimSpace(ev.ConversationID), "antigravity", strings.TrimSpace(ev.TranscriptPath), "", false)
	if text == "" {
		return writeAntigravityJSON(out, antigravityInjectResult{})
	}
	return writeAntigravityJSON(out, antigravityInjectResult{
		InjectSteps: []antigravityInjectStep{makeSystemStep(text)},
	})
}

func antigravityPreToolUse(ctx context.Context, cfgPath string, in *os.File, out io.Writer) error {
	raw, err := readPayload(in)
	if err == nil && raw == nil {
		guardUsage("antigravity-hook PreToolUse", "It translates Antigravity PreToolUse payloads onto Mellions' "+
			"secret-check, shared-tree-check, pr-body-check, and clock-check guards.")
		return nil
	}
	if err != nil {
		return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", err))
	}
	var ev antigravityEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", err))
	}
	if ev.ToolCall.Name == "" {
		return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", errors.New("it names no tool")))
	}

	here := antigravityHere(ev)
	session := strings.TrimSpace(ev.ConversationID)

	switch ev.ToolCall.Name {
	case "run_command":
		var a struct {
			CommandLine string `json:"CommandLine"`
		}
		if len(ev.ToolCall.Args) > 0 {
			if err := json.Unmarshal(ev.ToolCall.Args, &a); err != nil {
				return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", err))
			}
		}
		if os.Getenv("MELLIONS_SECRET_CHECK") != "off" {
			if findings := secretread.ScanBash(a.CommandLine); len(findings) > 0 {
				return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: secretDenyReason(findings)})
			}
		}
		synth := claudeToolPayload("Bash", here, session, map[string]string{"command": a.CommandLine})
		if reason := bashDeny(synth); reason != "" {
			return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: reason})
		}
		if cfg, err := loadConfig(cfgPath); err == nil {
			if reason := sharedtree.Deny(synth, sharedEstate(cfg)); reason != "" {
				return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: reason})
			}
		}
		if reason := prbody.Deny(synth, func(cwd, repo string) string {
			return defaultBranch(ctx, cwd, repo)
		}); reason != "" {
			return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: reason})
		}
		return writeAntigravityJSON(out, antigravityToolResult{})

	case "read_file":
		var a struct {
			Path string `json:"Path"`
		}
		if len(ev.ToolCall.Args) > 0 {
			if err := json.Unmarshal(ev.ToolCall.Args, &a); err != nil {
				return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", err))
			}
		}
		if os.Getenv("MELLIONS_SECRET_CHECK") != "off" {
			if findings := secretread.ScanPath(a.Path); len(findings) > 0 {
				return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: secretDenyReason(findings)})
			}
		}
		return writeAntigravityJSON(out, antigravityToolResult{})

	case "edit_file", "write_file":
		var a struct {
			Path string `json:"Path"`
		}
		if len(ev.ToolCall.Args) > 0 {
			if err := json.Unmarshal(ev.ToolCall.Args, &a); err != nil {
				return writeAntigravityJSON(out, antigravityDeny("antigravity-hook PreToolUse", err))
			}
		}
		tool := "Edit"
		if ev.ToolCall.Name == "write_file" {
			tool = "Write"
		}
		if cfg, err := loadConfig(cfgPath); err == nil {
			synth := claudeToolPayload(tool, here, session, map[string]string{"file_path": a.Path})
			if reason := sharedtree.Deny(synth, sharedEstate(cfg)); reason != "" {
				return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: reason})
			}
		}
		return writeAntigravityJSON(out, antigravityToolResult{})

	case "send_message":
		// Match clock-check: fail open so a broken payload never blocks
		// cross-agent messaging.
		now := time.Now().UTC()
		if at := strings.TrimSpace(os.Getenv("MELLIONS_CLOCK_NOW")); at != "" {
			if t, err := time.Parse("15:04:05", at); err == nil {
				now = t
			} else {
				return writeAntigravityJSON(out, antigravityToolResult{})
			}
		}
		var a struct {
			Message any `json:"Message"`
		}
		if json.Unmarshal(ev.ToolCall.Args, &a) == nil {
			if msg, ok := a.Message.(string); ok {
				if reason := clockDeny(msg, now); reason != "" {
					return writeAntigravityJSON(out, antigravityToolResult{Decision: "deny", Reason: reason})
				}
			}
		}
		return writeAntigravityJSON(out, antigravityToolResult{})

	default:
		return writeAntigravityJSON(out, antigravityToolResult{})
	}
}

func antigravityDeny(name string, err error) antigravityToolResult {
	advice := "Retry it."
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) {
		advice = "Retry it; a call of several MiB can outlast the hook's read, so split one that large."
	}
	return antigravityToolResult{
		Decision: "deny",
		Reason: "This tool call was not examined: mellions " + name + " could not read its hook " +
			"payload (" + err.Error() + "), so the guard refused it rather than let it through unread. " +
			"Nothing about the call itself was judged. " + advice,
	}
}

func claudeToolPayload(tool, cwd, session string, input map[string]string) []byte {
	b, _ := json.Marshal(map[string]any{
		"tool_name":  tool,
		"cwd":        cwd,
		"session_id": session,
		"tool_input": input,
	})
	return b
}
