// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"encoding/json"
	"fmt"
	"time"
)

type nativeResult struct {
	Kind    string   `json:"kind"`
	Cost    *float64 `json:"reported_cost_usd,omitempty"`
	Denials int      `json:"permission_denials,omitempty"`
	Usage   *struct {
		Input         int `json:"input_tokens"`
		Output        int `json:"output_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
	} `json:"usage,omitempty"`
}

func (result *nativeResult) describe() string {
	if result == nil {
		return "unavailable"
	}
	text := fmt.Sprintf("%s | %d permission denials", result.Kind, result.Denials)
	if u := result.Usage; u != nil {
		text += fmt.Sprintf(" | tokens %d input, %d output, %d cache read, %d cache write",
			u.Input, u.Output, u.CacheRead, u.CacheCreation)
	}
	return text
}

func (run *nativeRun) observe(line []byte) bool {
	var ev struct {
		Type    string            `json:"type"`
		Subtype string            `json:"subtype"`
		Session string            `json:"session_id"`
		Parent  string            `json:"parent_tool_use_id"`
		Error   string            `json:"error"`
		IsError bool              `json:"is_error"`
		Cost    *float64          `json:"total_cost_usd"`
		Denials []json.RawMessage `json:"permission_denials"`
		Errors  []string          `json:"errors"`
		Usage   json.RawMessage   `json:"usage"`
		Message struct {
			Content []struct {
				Type string `json:"type"`
				Name string `json:"name"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &ev) != nil || run.Problem != "" {
		return false
	}
	activity := ""
	switch {
	case ev.Parent != "":
		return false
	case ev.Type == "result" || (ev.Type == "system" && ev.Subtype == "init"):
		if ev.Session != run.Session {
			run.Problem = "Claude did not report the requested session ID"
			activity = "session identity mismatch"
			break
		}
		run.Confirmed = true
		if ev.Type == "system" {
			activity = "Claude initialized"
			break
		}
		kind := "error"
		switch {
		case ev.Subtype == "error_max_budget_usd":
			kind = "budget limit"
		case len(ev.Errors) == 1 && ev.Errors[0] == "No conversation found with session ID: "+run.Session:
			kind = "session unavailable"
		case ev.Subtype == "success" && !ev.IsError:
			kind = "success"
		case run.Activity == "Claude reported an authentication failure":
			kind = "authentication failure"
		}
		run.Result = &nativeResult{Kind: kind, Cost: ev.Cost, Denials: len(ev.Denials)}
		_ = json.Unmarshal(ev.Usage, &run.Result.Usage)
		activity = "Claude reported " + kind
	case ev.Session != run.Session:
		return false
	case ev.Type == "system":
		switch ev.Subtype {
		case "permission_denied":
			activity = "Claude denied a tool permission"
		case "api_retry":
			activity = "Claude reported an API retry"
		case "task_started":
			activity = "Claude started a background task"
		case "task_notification":
			activity = "Claude reported a background task update"
		}
	case ev.Type == "assistant":
		activity = "assistant response"
		if ev.Error == "authentication_failed" {
			activity = "Claude reported an authentication failure"
		}
		for _, block := range ev.Message.Content {
			if block.Type != "tool_use" {
				continue
			}
			activity = "Claude requested a tool"
			switch block.Name {
			case "Read", "Edit", "Write", "Bash", "Grep", "Glob", "Agent", "WebFetch", "WebSearch":
				activity += " (" + block.Name + ")"
			}
		}
	case ev.Type == "user":
		for _, block := range ev.Message.Content {
			if block.Type == "tool_result" {
				activity = "tool returned"
				break
			}
		}
	}
	if activity == "" {
		return false
	}
	run.Activity, run.ActivityAt = activity, time.Now().UTC()
	return true
}
