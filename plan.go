package main

import (
	"encoding/json"
	"fmt"
	"time"
)

// Window is one limit of the user's Claude plan: how full it is, from 0 to 1, and when it empties.
type Window struct {
	Used   float64 `json:"used"`
	Resets int64   `json:"resets"` // milliseconds
}

// Plan is how much of the Claude plan is used. Claude Code says so along with its answers, so nobody has to ask for it.
type Plan struct {
	Session *Window `json:"session,omitempty"` // five hours
	Week    *Window `json:"week,omitempty"`
	T       int64   `json:"t"`
}

// planFrom reads a rate_limit_event. Someone on an API key has no plan, and then there is nothing in it.
func planFrom(line []byte) {
	type window struct {
		Used   *float64 `json:"utilization"`
		Resets int64    `json:"resetsAt"`
	}
	var e struct {
		Info struct {
			window
			Kind    string            `json:"rateLimitType"`
			Windows map[string]window `json:"unifiedWindows"`
		} `json:"rate_limit_info"`
	}
	if json.Unmarshal(line, &e) != nil {
		return
	}
	if e.Info.Windows == nil { // older versions only name the limit that is nearly full
		e.Info.Windows = map[string]window{e.Info.Kind: e.Info.window}
	}
	S.Lock()
	changed := false
	for kind, at := range map[string]**Window{"five_hour": &S.Plan.Session, "seven_day": &S.Plan.Week} {
		if w := e.Info.Windows[kind]; w.Used != nil && w.Resets > 0 {
			now := Window{Used: min(1, max(0, *w.Used)), Resets: w.Resets * 1000}
			changed = changed || *at == nil || **at != now
			*at = &now
		}
	}
	if changed {
		S.Plan.T = time.Now().UnixMilli()
		S.save("plan")
	}
	S.Unlock()
	if changed {
		hub.send(map[string]any{"type": "config"})
	}
}

// String is how a bot hears it.
func (w *Window) String() string {
	if time.Now().UnixMilli() >= w.Resets {
		return "just started over"
	}
	return fmt.Sprintf("%.0f%% used, starts over %s", w.Used*100, time.UnixMilli(w.Resets).Format("Mon 2 Jan 15:04"))
}
