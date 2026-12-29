package main

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// What the user writes only reaches a working bot when one of its tools finishes, and then it still has to stop for it. So a
// question gets its own quick answer next to the job, from the same chat. The job goes on and hears about it.

const asideAsk = `[A quick answer next to your job]
You're in the middle of a job. It goes on by itself, so you have no tools in this answer, and you don't promise anything.
What you're doing right now: %s
What you did so far:
%s
They just wrote: %s

Start with the one word that fits:
ANSWER and then the answer, when they ask something you can tell from the chat, what your tools found or the lines above. Also when they're waiting for an answer to something they asked before. One or two short lines, only what they asked. If it isn't known yet, say that and what it hangs on.
BOTH and then the answer, when they ask something and also want something done or changed.
PASS when they only want something done or changed, or when the answer has to be looked up or worked out first.
DONE when there's nothing to say to it.`

var (
	asideFor  = 40 * time.Second
	asideWord = regexp.MustCompile(`(?s)^\W*(ANSWER|BOTH|PASS|DONE)\b[\s:,.*-]*(.*)$`)
)

// shows sets the status of a job that's still there. One that's done meanwhile would look busy for good.
func (r *Run) shows(state, tool string) {
	runMu.Lock()
	defer runMu.Unlock()
	if runs[r.Chat+"|"+r.Bot] == r {
		r.status(state, tool)
	}
}

func (r *Run) answerAside(text string) {
	r.aside.Lock()
	defer r.aside.Unlock()
	r.mu.Lock()
	was, tool := r.state, r.tool
	r.mu.Unlock()
	const busy = "Answering you"
	r.shows(busy, "")
	word, says := r.quick(text, was)
	r.mu.Lock()
	quit, same := r.quit, r.state == busy
	r.mu.Unlock()
	if same { // or the job is at the next step already
		r.shows(was, tool)
	}
	if quit {
		return
	}
	if word == "ANSWER" || word == "BOTH" {
		t, files := r.linked(says)
		S.post(r.Chat, Msg{From: r.Bot, Text: t, Files: files})
	}
	note := "The user said: " + text + "\nYou already answered that next to the job: " + clip(says, 600) + "\nDon't answer it again."
	runMu.Lock()
	works := runs[r.Chat+"|"+r.Bot] == r
	if works {
		switch word {
		case "ANSWER":
			r.mu.Lock()
			r.notes = append(r.notes, note)
			r.mu.Unlock()
		case "BOTH":
			r.hear(text + "\n(You already answered the question in it: " + clip(says, 600) + ". Don't answer it again, do the rest.)")
		case "DONE":
		default:
			r.hear(text)
		}
	}
	runMu.Unlock()
	if !works && word != "ANSWER" && word != "DONE" { // the job finished meanwhile
		if word == "BOTH" {
			text = note + " Do the rest of what they said."
		}
		again(r.Chat, r.Bot, text, r.group)
	}
}

// quick asks the bot's own model for that answer. No word means the job has to deal with it, like before.
func (r *Run) quick(text, doing string) (word, says string) {
	r.mu.Lock()
	did := append([]string{}, r.did...)
	for _, g := range r.going {
		did = append(did, "- still running: "+clip(g.what, 200))
	}
	r.mu.Unlock()
	if len(did) == 0 {
		did = []string{"- nothing yet"}
	}
	done := redact(strings.Join(did, "\n")) // takes the lock itself
	S.Lock()
	b := S.bot(r.Bot)
	if b == nil || S.provider(b.Provider) == nil {
		S.Unlock()
		return "", ""
	}
	p := *S.provider(b.Provider)
	p.Key = unseal(p.Key)
	req := Req{System: systemPrompt(b, r.Chat), Model: b.Model, Effort: "low", Dir: S.home(b.ID), Msgs: history(b, r.Chat, "")}
	last := &req.Msgs[len(req.Msgs)-1]
	last.Text = strings.Replace(last.Text, "[Continue.]", "", 1) + "\n\n" + fmt.Sprintf(asideAsk, doing, done, text)
	S.Unlock()
	ctx, stop := context.WithTimeout(context.Background(), asideFor)
	defer stop()
	res, err := ask(ctx, p, req, Sink{Delta: func(string) {}, Say: func(string) {}})
	if res.Usage.Calls > 0 {
		S.spend(r.Bot, res.Usage)
	}
	m := asideWord.FindStringSubmatch(strings.TrimSpace(res.Text))
	if err != nil || m == nil || (m[1] == "ANSWER" || m[1] == "BOTH") && strings.TrimSpace(m[2]) == "" {
		return "", ""
	}
	return m[1], strings.TrimSpace(m[2])
}
