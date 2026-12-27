package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

// Job is one thing a bot does to a computer. The host does its own; a linked device gets the same Job over the line.
type Job struct {
	ID   string            `json:"id,omitempty"`
	Op   string            `json:"op"`
	Path string            `json:"path,omitempty"`
	Dir  string            `json:"dir,omitempty"`
	Text string            `json:"text,omitempty"`
	Old  string            `json:"old,omitempty"`
	Cmd  string            `json:"cmd,omitempty"`
	Deep bool              `json:"deep,omitempty"` // look inside files too
	From int               `json:"from,omitempty"`
	Secs int               `json:"secs,omitempty"`
	Env  map[string]string `json:"env,omitempty"`
	Act  *Act              `json:"act,omitempty"` // a step on the screen
}

func (j Job) do(ctx context.Context) (string, error) {
	switch j.Op {
	case "run":
		return j.run(ctx)
	case "read":
		return j.read()
	case "write":
		keep(j.Path)
		if err := os.MkdirAll(filepath.Dir(j.Path), 0755); err != nil {
			return "", err
		}
		if err := os.WriteFile(j.Path, []byte(j.Text), 0644); err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved %s (%s)", j.Path, size(int64(len(j.Text)))), nil
	case "edit":
		return j.edit()
	case "find":
		return j.find(ctx)
	case "screen":
		return j.screen(ctx)
	}
	return "", errors.New("this Hench is too old for that. Update it on that computer")
}

// keep puts the old version of a file aside before a bot changes it, now that nobody is asked first. Two weeks, up to 20 MB each.
func keep(p string) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 20<<20 || inside(real(p), real(filepath.Join(S.dir, "files"))) {
		return
	}
	dir := filepath.Join(S.dir, "undo")
	os.MkdirAll(dir, 0700)
	old, _ := os.ReadDir(dir)
	for _, e := range old {
		if i, err := e.Info(); err == nil && time.Since(i.ModTime()) > 14*24*time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	copyFile(p, free(dir, time.Now().Format("2006-01-02 15.04.05 ")+filepath.Base(p)))
}

func (j Job) read() (string, error) {
	st, err := os.Stat(j.Path)
	if err != nil {
		return "", errors.New("no such file: " + j.Path)
	}
	if st.IsDir() {
		es, err := os.ReadDir(j.Path)
		if err != nil {
			return "", err
		}
		var sb strings.Builder
		for i, e := range es {
			if i == 200 {
				fmt.Fprintf(&sb, "… and %d more\n", len(es)-i)
				break
			}
			if e.IsDir() {
				sb.WriteString(e.Name() + "/\n")
			} else if inf, err := e.Info(); err == nil {
				fmt.Fprintf(&sb, "%s  %s\n", e.Name(), size(inf.Size()))
			}
		}
		if sb.Len() == 0 {
			return "(empty folder)", nil
		}
		return sb.String(), nil
	}
	text, err := extract(j.Path, st.Size())
	if err != nil {
		return "", err
	}
	rs := []rune(text)
	if j.From >= len(rs) && j.From > 0 {
		return "(end of file)", nil
	}
	rs = rs[max(j.From, 0):]
	if len(rs) > toolMax-200 {
		return string(rs[:toolMax-200]) + fmt.Sprintf("\n[more: read again with from=%d; %d characters left]", j.From+toolMax-200, len(rs)-toolMax+200), nil
	}
	return string(rs), nil
}

func (j Job) edit() (string, error) {
	b, err := os.ReadFile(j.Path)
	if err != nil {
		return "", err
	}
	old, neu, s := j.Old, j.Text, string(b)
	if old == "" {
		return "", errors.New("old is empty")
	}
	if !strings.Contains(s, old) && strings.Contains(s, "\r\n") {
		old, neu = strings.ReplaceAll(old, "\n", "\r\n"), strings.ReplaceAll(neu, "\n", "\r\n")
	}
	keep(j.Path)
	switch strings.Count(s, old) {
	case 0:
		return "", errors.New("that snippet isn't in the file")
	case 1:
		return "Edited", os.WriteFile(j.Path, []byte(strings.Replace(s, old, neu, 1)), 0644)
	}
	return "", errors.New("that snippet appears more than once; include more around it")
}

func (j Job) find(ctx context.Context) (string, error) {
	dir, q := j.Path, strings.ToLower(j.Text)
	var sb strings.Builder
	hits, seen, stop := 0, 0, time.Now().Add(20*time.Second)
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || hits >= 60 || seen > 200000 || time.Now().After(stop) {
			return fs.SkipAll
		}
		seen++
		if d.IsDir() {
			if n := d.Name(); p != dir && (n == "node_modules" || n == ".git" || n == "$Recycle.Bin" || n == ".output") {
				return fs.SkipDir
			}
		}
		rel, _ := filepath.Rel(dir, p)
		if !j.Deep {
			ok, _ := filepath.Match(q, strings.ToLower(d.Name()))
			if ok || strings.Contains(strings.ToLower(d.Name()), q) {
				sb.WriteString(rel + "\n")
				hits++
			}
			return nil
		}
		if i, err := d.Info(); d.IsDir() || err != nil || i.Size() > 2<<20 || !i.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || !utf8.Valid(b) {
			return nil
		}
		for n, line := range strings.Split(string(b), "\n") {
			if strings.Contains(strings.ToLower(line), q) {
				fmt.Fprintf(&sb, "%s:%d: %s\n", rel, n+1, clip(strings.TrimSpace(line), 160))
				if hits++; hits >= 60 {
					break
				}
			}
		}
		return nil
	})
	if hits == 0 {
		return "Nothing found.", nil
	}
	return sb.String(), nil
}

func (j Job) run(ctx context.Context) (string, error) {
	if j.Secs <= 0 {
		j.Secs = 120
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(min(j.Secs, 1800))*time.Second)
	defer cancel()
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
			"[Console]::OutputEncoding=[Text.Encoding]::UTF8; $ProgressPreference='SilentlyContinue'; "+j.Cmd)
	case "darwin":
		c = exec.CommandContext(ctx, "/bin/zsh", "-c", j.Cmd)
	default:
		c = exec.CommandContext(ctx, "sh", "-c", j.Cmd)
	}
	c.Dir = j.Dir
	c.Env = os.Environ()
	for k, v := range j.Env {
		c.Env = append(c.Env, k+"="+v)
	}
	big := &capped{max: 400 << 10, tail: &tail{}}
	c.Stdout, c.Stderr = big, big
	quiet(c)
	c.Cancel = func() error { return killTree(c) }
	c.WaitDelay = 2 * time.Second
	err := c.Run()
	res := strings.TrimSpace(big.String())
	S.Lock()
	code := S.Cfg.Token
	S.Unlock()
	if len(code) > 8 { // opens Hench itself, and bots may read its folder
		res = strings.ReplaceAll(res, code, "••••")
	}
	if ctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("stopped after %d seconds", j.Secs)
	}
	if err != nil {
		return res, err
	}
	if res == "" {
		return "(no output)", nil
	}
	return res, nil
}

// Spot is where a path really points on the computer it belongs to.
type Spot struct {
	Path    string `json:"path"`
	Real    string `json:"real"`   // links followed
	Folder  string `json:"folder"` // the folder it is or sits in
	Dir     bool   `json:"dir"`
	There   bool   `json:"there"`
	Private bool   `json:"private"` // Hench's own data
}

// spot works out a path typed by a bot. Relative ones start at base.
func spot(p, base string) (Spot, error) {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		return Spot{}, errors.New("network paths are blocked; opening one hands your Windows sign-in to that server") // checked before anything touches the path
	}
	if h, err := os.UserHomeDir(); err == nil && (p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`)) {
		p = filepath.Join(h, p[1:])
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	s := Spot{Path: filepath.Clean(p)}
	s.Real = real(s.Path)
	st, err := os.Stat(s.Real)
	s.There, s.Dir = err == nil, err == nil && st.IsDir()
	s.Folder = s.Real
	if !s.Dir {
		s.Folder = filepath.Dir(s.Real)
	}
	s.Private = inside(s.Real, real(S.dir)) && !inside(s.Real, real(filepath.Join(S.dir, "files")))
	return s, nil
}
