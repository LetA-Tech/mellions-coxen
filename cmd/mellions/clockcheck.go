// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// clockSlack is how far ahead of the host clock a stamp may read before it is
// named: a minute written rounded up (01:15Z at 01:14:30) is not a slip.
const clockSlack = 60 * time.Second

// clockTime finds a UTC time written HH:MMZ or HH:MM:SSZ. The optional first
// group is a date and separator in front of it: a time that belongs to a date
// is not a stamp of today, so it is not compared.
var clockTime = regexp.MustCompile(`(\d{4}-\d{2}-\d{2}[T ]+)?(\d{2}):(\d{2})(?::(\d{2}))?Z`)

// cmdClockCheck reads a PreToolUse payload on stdin and warns about a SendMessage
// whose stamp is more than a minute ahead of the host clock. The stamp is the
// first time in the message's header, which clockHeader defines. Everything
// else is silence.
//
// It never refuses: a refusal here stops one session reaching another. The
// message is on its way when the warning is read, so the warning carries the
// right time for a correction. A payload that is absent, unreadable, another
// tool's or of an unexpected shape is silence, and so is a clock that cannot be
// read. -now (HH:MM:SS UTC) replaces the host clock so a test needs neither a
// sleep nor the wall time.
func cmdClockCheck(args []string) error {
	fs := newFlagSet("clock-check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	at := fs.String("now", "", "the time to compare with, HH:MM:SS UTC; the host clock when empty")
	if err := fs.Parse(args); err != nil {
		return err
	}
	now := time.Now().UTC()
	if *at != "" {
		t, err := time.Parse("15:04:05", *at)
		if err != nil {
			return fmt.Errorf("clock-check: -now %q is not HH:MM:SS", *at)
		}
		now = t
	}
	raw, err := readPayload(os.Stdin)
	if raw == nil {
		if err == nil {
			guardUsage("clock-check", "It warns about a SendMessage whose stamp, the first time in its header "+
				"(its first line up to the first \": \", or up to the first \", \" when the line has none), "+
				"is more than a minute ahead of the host clock. It refuses nothing.")
		}
		return nil
	}

	var ev struct {
		ToolName string `json:"tool_name"`
		Input    struct {
			Message any `json:"message"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(raw, &ev) != nil || ev.ToolName != "SendMessage" {
		return nil
	}
	msg, _ := ev.Input.Message.(string)
	return emitWarning(clockWarning(msg, now))
}

// clockHeader is the part of a message that can carry its stamp: the first line
// up to its first ": ", or, when it has none, up to its first ", ". A time
// after that, or on a later line, is content (a deadline, a schedule) and is
// never judged.
func clockHeader(message string) string {
	line, _, _ := strings.Cut(message, "\n")
	if head, _, ok := strings.Cut(line, ": "); ok {
		return head
	}
	head, _, _ := strings.Cut(line, ", ")
	return head
}

// clockWarning returns the note for a message whose stamp is ahead, or "". Only the
// time-of-day of now is read: the stamp is taken as today in UTC, and one more
// than twelve hours from the clock is the neighbouring day's, so a stamp just
// either side of midnight is compared across it.
func clockWarning(message string, now time.Time) string {
	line := clockHeader(message)
	loc := clockTime.FindStringSubmatchIndex(line)
	if loc == nil || loc[2] >= 0 {
		return ""
	}
	// A time inside a longer token (v1.2:03Z, 101:14Z, 01:14Zulu) is not a stamp.
	if loc[0] > 0 && (isASCIIAlnum(line[loc[0]-1]) || line[loc[0]-1] == ':' || line[loc[0]-1] == '.') {
		return ""
	}
	if loc[1] < len(line) && isASCIIAlnum(line[loc[1]]) {
		return ""
	}
	h, _ := strconv.Atoi(line[loc[4]:loc[5]])
	m, _ := strconv.Atoi(line[loc[6]:loc[7]])
	s := 0
	if loc[8] >= 0 {
		s, _ = strconv.Atoi(line[loc[8]:loc[9]])
	}
	if h > 23 || m > 59 || s > 59 {
		return ""
	}

	now = now.UTC()
	nowOfDay := time.Duration(now.Hour())*time.Hour + time.Duration(now.Minute())*time.Minute +
		time.Duration(now.Second())*time.Second + time.Duration(now.Nanosecond())
	stamp := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	ahead := stamp - nowOfDay
	switch {
	case ahead > 12*time.Hour:
		ahead -= 24 * time.Hour
	case ahead < -12*time.Hour:
		ahead += 24 * time.Hour
	}
	if ahead <= clockSlack {
		return ""
	}
	text := line[loc[0]:loc[1]]
	return fmt.Sprintf("The header of this message (its first line, up to the first \": \", or up to "+
		"the first \", \" when the line has none) carries the time %s, which is %s ahead of the host "+
		"clock: `date -u` reads %s, so the right stamp is %s. This is a warning; the message was not "+
		"stopped. If its reader schedules by the stamp, send a one-line correction with the right time, "+
		"and write the next stamp from `date -u`, not from memory. If %s is a time you mean to schedule "+
		"rather than a stamp, it belongs after the first \": \" or on a later line; only the header is judged.",
		text, ahead.Round(time.Second), now.Format("15:04:05")+"Z", now.Format("15:04")+"Z", text)
}

func isASCIIAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
