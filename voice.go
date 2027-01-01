package main

// Dictation: talk instead of type. HenchVoice does it, the maker's own app in voice/. It runs next to this program on the computer
// someone sits at, and gets a line of JSON for each thing it should do. A phone can't run it, so what's said there comes here and goes
// through the one on this computer. Nothing said leaves the user's own computers.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type voiceSays struct {
	ID    uint64          `json:"id"`
	Is    json.RawMessage `json:"is"`
	Error string          `json:"error"`
}

type speaker struct {
	in   io.WriteCloser
	gone chan struct{}
	wait map[uint64]chan voiceSays
}

var speech struct {
	sync.Mutex
	now  *speaker
	n    uint64
	idle *time.Timer
}

const voiceIdle = 10 * time.Minute // it goes this long after its last job when the hotkeys are off, since a model takes a lot of memory

func dictating() bool { S.Lock(); defer S.Unlock(); return S.Cfg.Dictate }

// speakUp starts HenchVoice. Call with speech locked.
func speakUp() (*speaker, error) {
	exe := os.Getenv("HENCH_VOICE") // for tests
	if exe == "" {
		var err error
		if exe, err = voiceExe(); err != nil {
			return nil, err
		}
	}
	home := filepath.Join(S.dir, "voice")
	os.MkdirAll(home, 0700)
	if own := filepath.Join(home, "settings.json"); missing(own) { // from when it was an app of its own
		if d, err := os.UserConfigDir(); err == nil {
			if b, err := os.ReadFile(filepath.Join(d, "dictation", "settings.json")); err == nil {
				os.WriteFile(own, b, 0600)
			}
		}
	}
	c := exec.Command(exe)
	if dictating() {
		c.Args = append(c.Args, "--on")
	}
	c.Env = append(os.Environ(), "DICTATION_HOME="+home)
	quiet(c)
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, errors.New("dictation couldn't start: " + err.Error())
	}
	s := &speaker{in: in, gone: make(chan struct{}), wait: map[uint64]chan voiceSays{}}
	go func() {
		lines := bufio.NewScanner(out)
		lines.Buffer(nil, 4<<20)
		for lines.Scan() {
			var v voiceSays
			if json.Unmarshal(lines.Bytes(), &v) != nil {
				continue
			}
			speech.Lock()
			if w := s.wait[v.ID]; w != nil {
				w <- v
				delete(s.wait, v.ID)
			}
			speech.Unlock()
		}
		c.Process.Kill()
		c.Wait()
		close(s.gone)
		speech.Lock()
		fell := speech.now == s
		if fell {
			speech.now = nil
		}
		speech.Unlock()
		if fell && dictating() { // nobody told it to stop
			time.Sleep(10 * time.Second)
			voiceUp()
		}
	}()
	return s, nil
}

func missing(p string) bool { _, err := os.Stat(p); return err != nil }

// hushed stops it. It goes by itself once nobody talks to it anymore.
func hushed() {
	speech.Lock()
	defer speech.Unlock()
	if speech.now != nil {
		speech.now.in.Close()
		speech.now = nil
	}
}

// voiceUp starts it with Hench, for the hotkeys.
func voiceUp() {
	if dictating() {
		tellVoice(context.Background(), "view", nil)
	}
}

func tellVoice(ctx context.Context, do string, to any) (json.RawMessage, error) {
	speech.Lock()
	if speech.now == nil {
		s, err := speakUp()
		if err != nil {
			speech.Unlock()
			return nil, err
		}
		speech.now = s
	}
	s, back := speech.now, make(chan voiceSays, 1)
	speech.n++
	id := speech.n
	s.wait[id] = back
	line, _ := json.Marshal(map[string]any{"id": id, "do": do, "to": to})
	_, err := s.in.Write(append(line, '\n'))
	if speech.idle == nil {
		speech.idle = time.AfterFunc(voiceIdle, voiceRest)
	}
	speech.idle.Reset(voiceIdle)
	speech.Unlock()
	if err == nil {
		select {
		case v := <-back:
			if v.Error != "" {
				return nil, errors.New(v.Error)
			}
			return v.Is, nil
		case <-s.gone:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	speech.Lock()
	delete(s.wait, id)
	speech.Unlock()
	if ctx.Err() != nil {
		return nil, errors.New("dictation took too long")
	}
	return nil, errors.New("dictation stopped. Try again")
}

func voiceRest() {
	if dictating() {
		return
	}
	var v struct{ Models []struct{ Progress *float64 } }
	speech.Lock()
	runs := speech.now != nil
	speech.Unlock()
	if !runs {
		return
	}
	b, _ := tellVoice(context.Background(), "view", nil) // which also winds the clock again
	json.Unmarshal(b, &v)
	for _, m := range v.Models {
		if m.Progress != nil { // it's still downloading
			return
		}
	}
	hushed()
}

// voiceDo is what Settings, Dictation asks for, always about the computer it's on. On a phone that's the main one.
func voiceDo(v in) (any, error) {
	ctx, stop := context.WithTimeout(v.ctx, 30*time.Second)
	defer stop()
	var to any = v.Text
	switch v.Do {
	case "on":
		if isPhone(v.from.dev) {
			return nil, errors.New("the hotkeys can only be switched on at the computer itself")
		}
		S.Lock()
		S.Cfg.Dictate = v.On
		S.save("config")
		S.Unlock()
		if !v.On {
			hushed()
			return tellVoice(ctx, "view", nil)
		}
	case "wake":
		to = v.On
	case "mic":
		if v.Text == "" {
			to = nil
		}
	case "view", "warm", "model", "open", "allow":
	default:
		return nil, errors.New("dictation doesn't know that one")
	}
	return tellVoice(ctx, v.Do, to)
}

// voiceHear turns a recording from a phone into text. The recording is gone right after.
func voiceHear(w http.ResponseWriter, q *http.Request) {
	reply(w)(func() (any, error) {
		f, err := os.CreateTemp("", "hench-said-*.wav")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		_, err = io.Copy(f, http.MaxBytesReader(w, q.Body, 40<<20)) // twenty minutes
		f.Close()
		if err != nil {
			return nil, errors.New("that recording didn't arrive whole. Try again")
		}
		ctx, stop := context.WithTimeout(q.Context(), 6*time.Minute) // a graphics card can take minutes the very first time
		defer stop()
		b, err := tellVoice(ctx, "hear", f.Name())
		if err != nil {
			return nil, err
		}
		var text string
		json.Unmarshal(b, &text)
		return map[string]string{"text": strings.TrimSpace(text)}, nil
	}())
}
