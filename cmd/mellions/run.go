// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const runUsage = `mellions run start --worktree DIR --profile DIR --prompt FILE --budget USD
mellions run list
mellions run status RUN_ID
mellions run watch RUN_ID
mellions run resume RUN_ID --prompt FILE --budget USD
`

func cmdRun(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Print(runUsage)
		return nil
	}
	if args[0] == "_supervise" && len(args) == 3 {
		return superviseRun(runStore(args[1]), args[2])
	}
	cfg, err := loadConfig("")
	if err != nil {
		return err
	}
	root, err := filepath.Abs(filepath.Join(cfg.home(), "runs"))
	if err != nil {
		return err
	}
	store := runStore(root)
	switch args[0] {
	case "start", "resume":
		return runDispatch(ctx, cfg, store, args[0], args[1:])
	case "list":
		if len(args) == 1 {
			return store.list()
		}
	case "status", "watch":
		if len(args) == 2 {
			return observeRun(ctx, store, args[1], args[0] == "watch")
		}
	}
	return errors.New(strings.TrimSpace(runUsage))
}

func runDispatch(ctx context.Context, cfg *Config, store runStore, verb string, args []string) error {
	var fs *flag.FlagSet
	if verb == "start" {
		fs = newFlagSet("run start", flag.ContinueOnError)
	} else {
		fs = newFlagSet("run resume", flag.ContinueOnError)
	}
	prompt := fs.String("prompt", "", "instruction file, relative to this terminal")
	budget := fs.Float64("budget", 0, "Claude's estimated USD limit for this invocation")
	var worktree, profile, prior string
	if verb == "start" {
		fs.StringVar(&worktree, "worktree", "", "Git checkout or worktree root")
		fs.StringVar(&profile, "profile", "", "existing isolated Claude config directory")
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		prior, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 || (verb == "resume" && prior == "") {
		return errors.New(usageLine("run " + verb))
	}
	run := nativeRun{Worktree: worktree, Profile: profile, Prompt: *prompt, Budget: *budget}
	if prior != "" {
		old, err := store.read(prior)
		if err != nil {
			return err
		}
		run.Worktree, run.GitDir, run.Profile, run.Session = old.Worktree, old.GitDir, old.Profile, old.Session
		run.Resumes = old.ID
	}
	if err := dispatchRun(ctx, cfg, store, &run); err != nil {
		return err
	}
	fmt.Println(run.ID)
	return nil
}

func observeRun(ctx context.Context, store runStore, id string, watch bool) error {
	var last string
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		run, state, err := store.snapshot(id)
		if err != nil {
			return err
		}
		if !watch {
			held := false
			if !run.Ended.IsZero() {
				if held, err = run.holdsLock(); err != nil {
					return err
				}
			}
			fmt.Println(run.summary(state))
			fmt.Printf("Claude version %s | profile %q | instruction %q | estimated budget $%s\n",
				run.Version, run.Profile, run.Prompt, strconv.FormatFloat(run.Budget, 'f', -1, 64))
			fmt.Printf("Native session %s (observed in stream: %t) | dispatched %s\n",
				run.Session, run.Confirmed, run.Started.Format(time.RFC3339))
			if run.Resumes != "" {
				fmt.Printf("Resumes run %s\n", run.Resumes)
			}
			if !run.Ended.IsZero() {
				fmt.Printf("Process outcome %s | ended %s\n", run.outcome(), run.Ended.Format(time.RFC3339))
				if held {
					fmt.Println("Worktree still held by a process of this run")
				}
			} else if state == "running" {
				fmt.Printf("Claude PID %d\n", run.PID)
			} else if state == "interrupted" {
				fmt.Println("Process outcome unknown")
			}
			fmt.Printf("Native result %s\n", run.Result.describe())
			if run.Problem != "" {
				fmt.Println(run.Problem)
			}
			fmt.Printf("Record %q\n", store.path(run.ID))
			return nil
		}
		key := state + run.ActivityAt.String()
		if key != last {
			fmt.Println(run.summary(state))
			last = key
		}
		if state != "starting" && state != "running" {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
