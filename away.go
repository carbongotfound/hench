package main

// A linked device's side. Its window is the host's window, passed through this computer's own local server, so the page still
// only ever talks to 127.0.0.1. Files and links open here, and the host's jobs for this computer run here.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Link is what a device keeps about its host.
type Link struct {
	Addr string `json:"addr"`
	FP   string `json:"fp"` // the host's certificate
	ID   string `json:"id"`
	Key  string `json:"key"` // sealed
	Host string `json:"host"`
}

var awayWindows atomic.Int32 // how many of this computer's windows are open

var silent = log.New(io.Discard, "", 0)

func linked() *Link {
	S.Lock()
	defer S.Unlock()
	return S.Cfg.Link
}

// pinned only ever talks to the one host whose certificate this device paired with.
func pinned(fp *string) *http.Transport {
	return &http.Transport{DialContext: (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 15 * time.Second}).DialContext, TLSHandshakeTimeout: 6 * time.Second, IdleConnTimeout: 60 * time.Second, MaxIdleConnsPerHost: 8,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13, VerifyConnection: func(c tls.ConnectionState) error { // the fingerprint is the check
			got := print256(c.PeerCertificates[0].Raw)
			if *fp == "" { // pairing: note it, the code proves it
				*fp = got
			}
			if got != *fp {
				return errors.New("this isn't the computer you linked with")
			}
			return nil
		}}}
}

var road struct {
	sync.Mutex
	link *Link
	rt   *http.Transport
	up   bool
	ver  string
	stop context.CancelFunc
}

// transport is shared so connections get reused.
func transport(l *Link) *http.Transport {
	road.Lock()
	defer road.Unlock()
	if road.link != l || road.rt == nil {
		fp := l.FP
		road.link, road.rt = l, pinned(&fp)
	}
	return road.rt
}

func (l *Link) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	q, err := http.NewRequestWithContext(ctx, method, "https://"+l.Addr+path, body)
	if err != nil {
		return nil, err
	}
	q.Header.Set("X-Hench", l.ID+"."+unseal(l.Key))
	return transport(l).RoundTrip(q)
}

// away answers this computer's window while it's linked.
func away(l *Link, w http.ResponseWriter, q *http.Request, mux http.Handler) {
	path := q.URL.Path
	switch path {
	case "/open", "/api/show", "/api/quit", "/api/here", "/api/leave", "/api/mesh", "/api/update", "/api/voice":
		mux.ServeHTTP(w, q)
		return
	}
	own := func() bool { c, err := q.Cookie("hench"); return err == nil && same(c.Value, S.Cfg.Token) }
	if (strings.HasPrefix(path, "/api/") || path == "/file") && !own() {
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	if path == "/api/open" {
		var v in
		if json.NewDecoder(io.LimitReader(q.Body, 64<<10)).Decode(&v) != nil {
			reply(w)(nil, errors.New("bad request"))
			return
		}
		v.ctx = q.Context()
		reply(w)(openAway(l, v))
		return
	}
	if path == "/api/events" {
		awayWindows.Add(1)
		defer awayWindows.Add(-1)
	}
	key := l.ID + "." + unseal(l.Key)
	(&httputil.ReverseProxy{Transport: transport(l), ErrorLog: silent, Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(&url.URL{Scheme: "https", Host: l.Addr})
		h := p.Out.Header
		for _, k := range []string{"Cookie", "Origin", "Referer"} { // checked already, and the cookie is only for this computer
			h.Del(k)
		}
		h.Set("X-Hench", key)
		h.Set("X-Port", fmt.Sprint(port))
	}, ErrorHandler: func(w http.ResponseWriter, q *http.Request, err error) {
		if q.Method == "GET" && !strings.HasPrefix(path, "/api/") && path != "/file" && path != "/oauth" { // show this computer's own copy of the page, which then says the host is off
			local := q.Clone(q.Context())
			local.URL = &url.URL{Path: path}
			mux.ServeHTTP(w, local)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]any{"error": "Can't reach " + l.Host + " right now", "away": true})
	}}).ServeHTTP(w, q)
}

// openAway opens a link here, or fetches a file from the host into Downloads and opens that.
func openAway(l *Link, v in) (any, error) {
	if v.Text != "" {
		return nil, openURL(v.Text)
	}
	res, err := l.request(v.ctx, "GET", fmt.Sprintf("/file?chat=%s&id=%s&n=%d&save=1", url.QueryEscape(v.Chat), url.QueryEscape(v.ID), v.N), nil)
	if err != nil {
		return nil, errors.New("can't reach " + l.Host + " right now")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("that file is gone from " + l.Host)
	}
	name, _ := url.QueryUnescape(res.Header.Get("X-Name"))
	home, _ := os.UserHomeDir()
	p := free(filepath.Join(home, "Downloads"), name)
	if err := saveNew(p, res.Body); err != nil {
		return nil, err
	}
	if v.On || !openable[strings.ToLower(filepath.Ext(p))] {
		return nil, reveal(p)
	}
	return nil, shellOpen(p)
}

func openURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return errors.New("won't open that kind of link")
	}
	return shellOpen(u.String())
}

// ---- the line to the host ----

func me() hello {
	S.Lock()
	defer S.Unlock()
	return hello{Name: S.Cfg.Name, OS: runtime.GOOS, Kind: S.Cfg.Kind}
}

// stayLinked keeps the line open for as long as this device is linked.
func stayLinked() {
	pause := time.Second
	for {
		l := linked()
		if l == nil {
			time.Sleep(time.Second)
			continue
		}
		began := time.Now()
		ctx, stop := context.WithCancel(context.Background())
		road.Lock()
		road.stop = stop
		road.Unlock()
		l.hold(ctx, stop)
		stop()
		road.Lock()
		road.up = false
		road.Unlock()
		if time.Since(began) > 20*time.Second {
			pause = time.Second
		}
		time.Sleep(pause)
		pause = min(pause*2, 15*time.Second)
	}
}

func redial() {
	road.Lock()
	defer road.Unlock()
	if road.stop != nil {
		road.stop()
	}
}

func (l *Link) hold(ctx context.Context, stop func()) {
	who, _ := json.Marshal(me())
	res, err := l.request(ctx, "GET", "/link/line?me="+url.QueryEscape(string(who)), nil)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return
	}
	quietly := time.AfterFunc(45*time.Second, stop) // the host says something every 15 seconds, or it's gone
	defer quietly.Stop()
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if r, err := l.request(ctx, "POST", "/link/ping", nil); err == nil {
					r.Body.Close()
				}
			}
		}
	}()
	var mu sync.Mutex
	doing := map[string]context.CancelFunc{}
	r := bufio.NewReaderSize(res.Body, 64<<10)
	for {
		b, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		quietly.Reset(45 * time.Second)
		var v struct {
			Job
			Host    string `json:"host"`
			Version string `json:"version"`
			Title   string `json:"title"`
			Chat    string `json:"chat"`
		}
		if json.Unmarshal(b, &v) != nil {
			continue
		}
		switch {
		case v.Host != "":
			S.Lock()
			if S.Cfg.Link == l && l.Host != v.Host {
				n := *l
				n.Host = v.Host
				S.Cfg.Link = &n // others read the old one without the lock
				S.save("config")
			}
			S.Unlock()
			road.Lock()
			road.up, road.ver = true, v.Version
			road.Unlock()
			if newer(v.Version, version) {
				go func() { checkNow(); follow() }()
			}
		case v.Op == "toast":
			toast(v.Title, v.Text, v.Chat)
		case v.Op == "cancel":
			mu.Lock()
			if c := doing[v.ID]; c != nil {
				c()
			}
			mu.Unlock()
		case v.Op != "":
			jc, cancel := context.WithCancel(ctx)
			mu.Lock()
			doing[v.ID] = cancel
			mu.Unlock()
			go func(j Job) {
				var d jobDone
				out, err := l.job(jc, j)
				d.Out = out
				if err != nil {
					d.Err = err.Error()
				}
				b, _ := json.Marshal(d)
				if r, err := l.request(ctx, "POST", "/link/done?id="+j.ID, bytes.NewReader(b)); err == nil {
					r.Body.Close()
				}
				cancel()
				mu.Lock()
				delete(doing, j.ID)
				mu.Unlock()
			}(v.Job)
		}
	}
}

// job does what the host asked for, on this computer.
func (l *Link) job(ctx context.Context, j Job) (string, error) {
	jobsOn.Add(1)
	defer jobsOn.Add(-1)
	S.Lock()
	no := S.Cfg.NoBots
	S.Unlock()
	if no {
		return "", errors.New("the user switched off bot access on that computer")
	}
	if j.Op == "screen" {
		return j.do(ctx)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if j.Op == "run" {
		s, err := spot(j.Dir, home)
		if err != nil {
			return "", err
		}
		j.Dir = s.Path
		return j.do(ctx)
	}
	s, err := spot(j.Path, home)
	if err != nil {
		return "", err
	}
	if j.Op == "spot" {
		b, _ := json.Marshal(s)
		return string(b), nil
	}
	if s.Private { // the host checks this as well, but it's this computer's secret
		return "", errors.New("that's Hench's own data and off limits")
	}
	switch j.Op {
	case "pull":
		f, err := os.Open(s.Path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return "", answered(l.request(ctx, "POST", "/link/blob?id="+j.ID, f))
	case "push":
		r, err := l.request(ctx, "GET", "/link/blob?id="+j.ID, nil)
		if err != nil {
			return "", err
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return "", errors.New("the file didn't come through")
		}
		return "", saveNew(s.Path, r.Body)
	}
	return j.do(ctx)
}

func answered(r *http.Response, err error) error {
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 300))
		return errors.New(strings.TrimSpace(string(b)))
	}
	return nil
}

// goTo moves this computer's open window to a chat.
func goTo(chat string) {
	if chat == "" {
		return
	}
	l := linked()
	if l == nil {
		hub.to("", map[string]any{"type": "goto", "chat": chat})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	answered(l.request(ctx, "POST", "/link/goto?chat="+url.QueryEscape(chat), nil)) // the page listens to the host
}

// ---- joining and leaving ----

func join(v in) (any, error) {
	addr, code := strings.TrimSpace(v.Text), strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(v.ID))
	if addr == "" || len(code) != 8 {
		return nil, errors.New("it needs the address and the 8 letter code from the host")
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(strings.Trim(addr, "[]"), fmt.Sprint(linkPort))
	}
	fp := ""
	rt := pinned(&fp)
	defer rt.CloseIdleConnections()
	post := func(path string, body any) (*http.Response, error) {
		ctx, cancel := context.WithTimeout(v.ctx, 20*time.Second)
		defer cancel()
		b, _ := json.Marshal(body)
		q, err := http.NewRequestWithContext(ctx, "POST", "https://"+addr+path, bytes.NewReader(b))
		if err != nil {
			return nil, errors.New("that address doesn't look right")
		}
		r, err := rt.RoundTrip(q)
		if err != nil {
			return nil, errors.New("no answer from " + addr + ". Check that Hench is open there and that both computers are on the same Tailscale or Meshnet")
		}
		b, err = io.ReadAll(io.LimitReader(r.Body, 64<<10))
		r.Body.Close()
		r.Body = io.NopCloser(bytes.NewReader(b))
		return r, err
	}
	// The first call only learns the certificate; the proof made from it follows.
	if _, err := post("/link/hello", nil); err != nil {
		return nil, err
	}
	h := me()
	h.Proof = proof(code, "device", fp)
	r, err := post("/link/pair", h)
	if err != nil {
		return nil, err
	}
	var got struct {
		hello
		Error string `json:"error"`
	}
	json.NewDecoder(r.Body).Decode(&got)
	if got.Error != "" {
		return nil, errors.New(got.Error)
	}
	if got.Key == "" || !same(got.Proof, proof(code, "host", fp+got.Key)) {
		return nil, errors.New("that computer couldn't prove it's your host, so nothing was linked")
	}
	l := &Link{Addr: addr, FP: fp, ID: got.ID, Key: seal(got.Key), Host: got.Name}
	if l.Key == "" {
		return nil, errors.New("couldn't lock the key away on this computer")
	}
	var moved error
	if v.On {
		moved = moveOut(v.ctx, l)
	}
	stopEverything()
	S.Lock()
	S.Cfg.Link = l
	S.save("config")
	S.Unlock()
	S.flush()
	if moved != nil {
		return map[string]string{"note": "Linked, but your bots stayed behind: " + moved.Error()}, nil
	}
	return map[string]string{"note": ""}, nil
}

func leave(in) (any, error) {
	S.Lock()
	S.Cfg.Link = nil
	S.save("config")
	S.Unlock()
	redial()
	return nil, nil
}

// findHosts asks Tailscale who's around and which of them is waiting for a device. Meshnet has no way to ask on Windows or a Mac.
func findHosts(v in) (any, error) {
	ctx, cancel := context.WithTimeout(v.ctx, 6*time.Second)
	defer cancel()
	out := []map[string]string{}
	bin := findCLI("tailscale")
	if bin == "" {
		return out, nil
	}
	c := exec.CommandContext(ctx, bin, "status", "--json")
	quiet(c)
	b, err := c.Output()
	var st struct {
		Peer map[string]struct {
			TailscaleIPs []string
			Online       bool
		}
	}
	if err != nil || json.Unmarshal(b, &st) != nil {
		return out, nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, p := range st.Peer {
		if !p.Online || len(p.TailscaleIPs) == 0 {
			continue
		}
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			fp := ""
			rt := pinned(&fp)
			defer rt.CloseIdleConnections()
			q, err := http.NewRequestWithContext(ctx, "GET", "https://"+net.JoinHostPort(ip, fmt.Sprint(meshPort))+"/link/hello", nil)
			if err != nil {
				return
			}
			r, err := rt.RoundTrip(q)
			if err != nil {
				return
			}
			defer r.Body.Close()
			var h hello
			if r.StatusCode == 200 && json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&h) == nil {
				mu.Lock()
				out = append(out, map[string]string{"addr": ip, "name": h.Name})
				mu.Unlock()
			}
		}(p.TailscaleIPs[0])
	}
	wg.Wait()
	return out, nil
}

// here is about the computer you're sitting at, linked or not.
func here(q *http.Request) (any, error) {
	road.Lock()
	up, ver := road.up, road.ver
	road.Unlock()
	S.Lock()
	defer S.Unlock()
	h := map[string]any{"name": S.Cfg.Name, "kind": S.Cfg.Kind, "os": runtime.GOOS, "autostart": S.Cfg.Autostart, "noBots": S.Cfg.NoBots, "version": version, "bots": len(S.Bots), "gitKey": S.Cfg.GitKey != ""}
	update.Lock()
	h["update"], h["updateErr"], h["updating"] = update.ready, update.err, update.yes
	update.Unlock()
	if l := S.Cfg.Link; l != nil {
		h["host"], h["up"], h["hostVersion"], h["follows"] = l.Host, up, ver, true
	}
	return h, nil
}

func setHere(v in) (any, error) {
	S.Lock()
	defer S.Unlock()
	was := S.Cfg
	if err := patch(v.Set, &S.Cfg, "name kind autostart noBots gitKey"); err != nil {
		return nil, err
	}
	if S.Cfg.GitKey != was.GitKey && S.Cfg.GitKey != "" {
		S.Cfg.GitKey = seal(strings.TrimSpace(S.Cfg.GitKey))
	}
	S.Cfg.Name = clip(strings.Join(strings.Fields(strings.NewReplacer("\"", "", ":", "").Replace(S.Cfg.Name)), " "), 40)
	if S.Cfg.Name == "" {
		S.Cfg.Name = computerName()
	}
	for _, d := range S.Cfg.Devices {
		if strings.EqualFold(d.Name, S.Cfg.Name) {
			S.Cfg.Name = was.Name
			return nil, errors.New("another computer already has that name")
		}
	}
	if S.Cfg.Autostart != was.Autostart {
		if err := setAutostart(S.Cfg.Autostart); err != nil {
			S.Cfg.Autostart = was.Autostart
			return nil, err
		}
	}
	S.save("config")
	if S.Cfg.Link != nil && (S.Cfg.Name != was.Name || S.Cfg.Kind != was.Kind) {
		redial() // the host hears the new name when the line opens again
	}
	hub.send(map[string]any{"type": "config"})
	return nil, nil
}

// ---- bringing bots along ----

type moving struct {
	Bots     []*Bot     `json:"bots"`
	Routines []*Routine `json:"routines"`
	Facts    []Fact     `json:"facts"`
	Skills   []Skill    `json:"skills"`
	Files    string     `json:"files"` // where files sat on the old computer
	Sep      string     `json:"sep"`
}

// moveOut sends this computer's bots to the host. They stay here too, so nothing is lost if it goes wrong.
func moveOut(ctx context.Context, l *Link) error {
	S.flush()
	S.Lock()
	m := moving{S.Bots, S.Routines, S.Facts, S.Skills, filepath.Join(S.dir, "files"), string(filepath.Separator)}
	meta, _ := json.Marshal(m)
	S.Unlock()
	pr, pw := io.Pipe()
	go func() {
		z := zip.NewWriter(pw)
		w, err := z.Create("move.json")
		if err == nil {
			_, err = w.Write(meta)
		}
		for _, sub := range []string{"chats", "files"} {
			root := filepath.Join(S.dir, sub)
			filepath.Walk(root, func(p string, i os.FileInfo, e error) error {
				if err != nil || e != nil || !i.Mode().IsRegular() || i.Size() > fileMax || strings.Contains(p, ".output") {
					return err
				}
				f, e := os.Open(p)
				if e != nil {
					return nil
				}
				defer f.Close()
				rel, _ := filepath.Rel(S.dir, p)
				var w io.Writer
				if w, err = z.Create(filepath.ToSlash(rel)); err == nil {
					_, err = io.Copy(w, f)
				}
				return err
			})
		}
		if e := z.Close(); err == nil {
			err = e
		}
		pw.CloseWithError(err)
	}()
	return answered(l.request(ctx, "POST", "/link/move", pr))
}

func moveIn(w http.ResponseWriter, q *http.Request) {
	if err := moveFrom(http.MaxBytesReader(w, q.Body, 4<<30)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func moveFrom(body io.Reader) error {
	tmp, err := os.CreateTemp("", "hench-move")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, body)
	if err != nil {
		return err
	}
	z, err := zip.NewReader(tmp, n)
	if err != nil {
		return errors.New("the package arrived broken")
	}
	var m moving
	f, err := z.Open("move.json")
	if err != nil {
		return errors.New("the package arrived broken")
	}
	err = json.NewDecoder(f).Decode(&m)
	f.Close()
	if err != nil {
		return err
	}
	S.Lock()
	come := map[string]bool{}
	for _, b := range m.Bots {
		if b != nil && idOK(b.ID) && S.bot(b.ID) == nil { // one that's here already came with an earlier try
			come[b.ID] = true
		}
	}
	S.Unlock()
	home := filepath.Join(S.dir, "files")
	for _, f := range z.File {
		part := strings.Split(f.Name, "/")
		for _, p := range part {
			if p == "" || p == "." || p == ".." || badName.MatchString(p) {
				part = nil
				break
			}
		}
		if len(part) < 2 || f.FileInfo().IsDir() {
			continue
		}
		switch {
		case part[0] == "files" && (come[part[1]] || part[1] == "avatars"):
		case part[0] == "chats" && len(part) == 2 && come[strings.TrimSuffix(part[1], ".jsonl")]:
		default:
			continue
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		to := filepath.Join(S.dir, filepath.FromSlash(f.Name))
		if part[0] == "chats" {
			err = moveChat(in, to, m, home)
		} else if err = saveNew(to, in); errors.Is(err, os.ErrExist) {
			err = nil
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	S.Lock()
	defer S.Unlock()
	for _, b := range m.Bots {
		if b == nil || !come[b.ID] || S.bot(b.ID) != nil {
			continue
		}
		base := b.Name
		for i := 2; S.botNamed(b.Name) != nil; i++ {
			b.Name = fmt.Sprintf("%s %d", base, i)
		}
		b.Folders, b.Provider, b.Model = nil, "", ""
		S.Bots = append(S.Bots, b)
	}
	for _, x := range m.Routines {
		if x != nil && come[x.Bot] && idOK(x.ID) {
			x.Paused = x.Paused || watchesFile(x.When) // that file is on the other computer
			S.Routines = append(S.Routines, x)
		}
	}
	for _, x := range m.Facts {
		if come[x.Bot] || x.Shared {
			S.Facts = append(S.Facts, x)
		}
	}
	for _, k := range m.Skills {
		dup := slices.ContainsFunc(S.Skills, func(o Skill) bool { return o.Bot == k.Bot && strings.EqualFold(o.Name, k.Name) })
		if !dup && k.Name != "" && (k.Bot == "" || come[k.Bot]) {
			S.Skills = append(S.Skills, k)
		}
	}
	S.save("bots", "routines", "facts", "skills")
	hub.send(map[string]any{"type": "bots"})
	return nil
}

func idOK(id string) bool {
	return id != "" && strings.Trim(id, "abcdefghijklmnopqrstuvwxyz0123456789") == ""
}

// moveChat rewrites a chat so its files point at where they live now.
func moveChat(in io.Reader, to string, m moving, home string) error {
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	r, w := bufio.NewReaderSize(in, 256<<10), bufio.NewWriter(out)
	for {
		b, err := r.ReadBytes('\n')
		var x Msg
		if len(b) > 1 && json.Unmarshal(b, &x) == nil {
			keep := x.Files[:0]
			for _, f := range x.Files { // a path from outside the moved folder would point at whatever sits there on this computer
				if rel, ok := strings.CutPrefix(f.Path, m.Files+m.Sep); ok {
					if p := filepath.Join(home, filepath.FromSlash(strings.ReplaceAll(rel, m.Sep, "/"))); inside(p, home) {
						f.Path = p
						keep = append(keep, f)
					}
				}
			}
			x.Files = keep
			nb, _ := json.Marshal(x)
			w.Write(append(nb, '\n'))
		}
		if err != nil {
			break
		}
	}
	return w.Flush()
}
