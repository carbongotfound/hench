package main

// The host's side of linking. One computer (the Mac mini, say) keeps the bots and talks to the AI. Others connect to it
// over Tailscale or NordVPN Meshnet, show its window, and lend it their files and commands. Devices always dial the host,
// so only the host has to accept connections.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const linkPort = 4647

type Device struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	OS    string `json:"os"`
	Kind  string `json:"kind"` // mini, laptop, desktop
	Hash  string `json:"hash"` // of its key
	Added int64  `json:"added"`
	Seen  int64  `json:"seen"`
}

func (d *Device) on() string {
	if d == nil {
		return ""
	}
	return " on " + d.Name
}

// deviceNamed finds the computer a bot means. Nil is this one.
func deviceNamed(name string) (*Device, error) {
	S.Lock()
	defer S.Unlock()
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" || low == strings.ToLower(S.Cfg.Name) {
		return nil, nil
	}
	names := []string{S.Cfg.Name}
	for _, d := range S.Cfg.Devices {
		if strings.ToLower(d.Name) == low {
			return &d, nil
		}
		names = append(names, d.Name)
	}
	return nil, errors.New("no computer called " + name + ". There is: " + strings.Join(names, ", "))
}

// ---- jobs on a device ----

type line struct {
	out  chan any
	seen time.Time
	stop context.CancelFunc
}
type errand struct {
	dev  string
	ch   chan jobDone
	file string // where a file being sent to or from the device sits here
}
type jobDone struct {
	Out string `json:"out"`
	Err string `json:"err"`
}

var wires = struct {
	sync.Mutex
	on   map[string]*line
	jobs map[string]*errand
}{on: map[string]*line{}, jobs: map[string]*errand{}}

func online(id string) bool {
	wires.Lock()
	defer wires.Unlock()
	return wires.on[id] != nil
}

func (d *Device) do(ctx context.Context, j Job) (string, error) { return d.send(ctx, j, "") }

func (d *Device) send(ctx context.Context, j Job, file string) (string, error) {
	j.ID = newID()
	w := &errand{dev: d.ID, ch: make(chan jobDone, 1), file: file}
	wires.Lock()
	l := wires.on[d.ID]
	if l != nil {
		select {
		case l.out <- j:
			wires.jobs[j.ID] = w
		default:
			l = nil
		}
	}
	wires.Unlock()
	if l == nil {
		return "", errors.New(d.Name + " isn't connected right now. It may be asleep or off")
	}
	defer func() {
		wires.Lock()
		delete(wires.jobs, j.ID)
		wires.Unlock()
	}()
	select {
	case r := <-w.ch:
		if r.Err != "" {
			return r.Out, errors.New(r.Err)
		}
		return r.Out, nil
	case <-ctx.Done():
		wires.Lock()
		if l := wires.on[d.ID]; l != nil {
			select {
			case l.out <- Job{ID: j.ID, Op: "cancel"}:
			default:
			}
		}
		wires.Unlock()
		return "", ctx.Err()
	}
}

func (d *Device) pull(ctx context.Context, path, dir string) (string, error) {
	os.MkdirAll(dir, 0700)
	to := free(dir, path[strings.LastIndexAny(path, `/\`)+1:])
	_, err := d.send(ctx, Job{Op: "pull", Path: path}, to)
	return to, err
}

func (d *Device) push(ctx context.Context, file, path string) error {
	_, err := d.send(ctx, Job{Op: "push", Path: path}, file)
	return err
}

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// free makes a name safe on every system and picks one nothing uses yet.
func free(dir, name string) string {
	name = badName.ReplaceAllString(name, "_")
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	p, ext := filepath.Join(dir, name), filepath.Ext(name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(p); err != nil {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i, ext))
	}
}

// tell sends something to one device without waiting, like a notification.
func tell(id string, v any) bool {
	wires.Lock()
	defer wires.Unlock()
	if l := wires.on[id]; l != nil {
		select {
		case l.out <- v:
			return true
		default:
		}
	}
	return false
}

func hangUp(id string) {
	wires.Lock()
	defer wires.Unlock()
	if l := wires.on[id]; l != nil {
		l.stop()
		delete(wires.on, id)
	}
	for _, w := range wires.jobs {
		if w.dev == id {
			select {
			case w.ch <- jobDone{Err: "that computer disconnected before it finished"}:
			default:
			}
		}
	}
}

// ---- the listener ----

// cert makes this computer's certificate once. Devices remember its fingerprint when they pair, so nobody can stand in for it.
func cert() (tls.Certificate, string, error) {
	S.Lock()
	defer S.Unlock()
	if S.Cfg.Cert == "" || unseal(S.Cfg.CertKey) == "" {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return tls.Certificate{}, "", err
		}
		n, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
		t := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: "Hench"}, NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(30, 0, 0)}
		der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
		if err != nil {
			return tls.Certificate{}, "", err
		}
		kb, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			return tls.Certificate{}, "", err
		}
		S.Cfg.Cert = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		S.Cfg.CertKey = seal(string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})))
		if S.Cfg.CertKey == "" {
			return tls.Certificate{}, "", errors.New("couldn't lock the key away on this computer")
		}
		S.save("config")
	}
	c, err := tls.X509KeyPair([]byte(S.Cfg.Cert), []byte(unseal(S.Cfg.CertKey)))
	if err != nil {
		return c, "", err
	}
	return c, print256(c.Certificate[0]), nil
}

func print256(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// meshAddrs lists this computer's Tailscale and Meshnet addresses. Both use 100.64.0.0/10. Hench never listens anywhere else.
func meshAddrs() []string {
	if v := os.Getenv("HENCH_MESH"); v != "" { // for tests
		return strings.Split(v, ",")
	}
	_, block, _ := net.ParseCIDR("100.64.0.0/10")
	out := []string{}
	is, _ := net.Interfaces()
	for _, i := range is {
		// some internet providers use the same range, so it has to be a tunnel too
		if low := strings.ToLower(i.Name); i.Flags&net.FlagUp == 0 || i.Flags&net.FlagPointToPoint == 0 && !strings.Contains(low, "tailscale") && !strings.Contains(low, "nord") {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && block.Contains(n.IP) {
				out = append(out, n.IP.String())
			}
		}
	}
	return out
}

// network tells the user which of the two is on here, so they don't have to go and look.
func network(v in) (any, error) {
	if v.Do == "start" {
		return startMesh(v.ctx, v.Text)
	}
	out := map[string][]string{"tailscale": {}, "meshnet": {}, "has": {}} // has: what's installed, so it can be started
	for _, which := range []string{"tailscale", "meshnet"} {
		if meshApp(which) != "" || which == "tailscale" && findCLI(which) != "" {
			out["has"] = append(out["has"], which)
		}
	}
	ctx, cancel := context.WithTimeout(v.ctx, 4*time.Second)
	defer cancel()
	ours := ""
	if bin := findCLI("tailscale"); bin != "" {
		c := exec.CommandContext(ctx, bin, "ip", "-4")
		quiet(c)
		b, _ := c.Output()
		ours = " " + strings.Join(strings.Fields(string(b)), " ") + " "
	}
	for _, a := range meshAddrs() {
		via := "meshnet"
		if strings.Contains(ours, " "+a+" ") {
			via = "tailscale"
		}
		out[via] = append(out[via], a)
	}
	return out, nil
}

// meshApp is where the app of one of the two is, if it's installed.
var meshApp = func(which string) string {
	p := map[string]string{"darwin tailscale": "/Applications/Tailscale.app", "darwin meshnet": "/Applications/NordVPN.app",
		"windows tailscale": filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale-ipn.exe"), "windows meshnet": filepath.Join(os.Getenv("ProgramFiles"), "NordVPN", "NordVPN.exe")}[runtime.GOOS+" "+which]
	if _, err := os.Stat(p); p == "" || err != nil {
		return ""
	}
	return p
}

// startMesh opens the app and says what's still to do. Only Tailscale can also be switched on from here, NordVPN has no way for Meshnet.
func startMesh(ctx context.Context, which string) (any, error) {
	name := map[string]string{"tailscale": "Tailscale", "meshnet": "NordVPN"}[which]
	if name == "" {
		return nil, errors.New("there's nothing called " + which)
	}
	app, bin := meshApp(which), ""
	if which == "tailscale" {
		bin = findCLI(which)
	}
	if app == "" && bin == "" {
		return nil, errors.New(name + " isn't installed on this computer")
	}
	if app != "" {
		c := exec.Command(app)
		if runtime.GOOS == "darwin" {
			c = exec.Command("open", "-a", app)
		}
		if err := c.Start(); err != nil {
			return nil, fmt.Errorf("%s didn't open: %w", name, err)
		}
		go c.Wait()
	}
	if which == "meshnet" {
		return map[string]string{"say": "NordVPN is opening. If it stays off here, switch Meshnet on in there."}, nil
	}
	if bin == "" {
		return map[string]string{"say": "Tailscale is opening. If it stays off here, connect it from its icon."}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	for ctx.Err() == nil { // the app needs a moment before it listens
		c := exec.CommandContext(ctx, bin, "up", "--timeout=8s") // nothing else, so it keeps the settings it had
		quiet(c)
		out, err := c.CombinedOutput()
		if err == nil {
			return map[string]string{"say": "Tailscale is on."}, nil
		}
		if strings.Contains(string(out), "https://login.") {
			return nil, errors.New("Tailscale wants you to sign in first. Do that in its app")
		}
		select {
		case <-ctx.Done():
		case <-time.After(1500 * time.Millisecond):
		}
	}
	return nil, errors.New("Tailscale didn't come on. Try it from its icon")
}

var meshPort = linkPort

var mesh = struct {
	sync.Mutex
	open map[string]net.Listener
	err  string
}{open: map[string]net.Listener{}}

// listen opens a door on every mesh address, and follows them as Tailscale or Meshnet turns on and off.
func listen(h http.Handler) {
	S.Lock()
	want := S.Cfg.Hosting && S.Cfg.Link == nil
	S.Unlock()
	addrs := map[string]bool{}
	if want {
		for _, a := range meshAddrs() {
			addrs[a] = true
		}
	}
	mesh.Lock()
	defer mesh.Unlock()
	for a, l := range mesh.open {
		if !addrs[a] {
			l.Close()
			delete(mesh.open, a)
		}
	}
	for a := range addrs {
		if mesh.open[a] != nil {
			continue
		}
		c, _, err := cert()
		var l net.Listener
		if err == nil {
			l, err = tls.Listen("tcp", net.JoinHostPort(a, fmt.Sprint(meshPort)), &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS13})
		}
		if err != nil {
			mesh.err = err.Error()
			continue
		}
		mesh.err = ""
		mesh.open[a] = l
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ErrorLog: silent}
		go func(a string) {
			srv.Serve(l)
			mesh.Lock()
			if mesh.open[a] == l {
				delete(mesh.open, a)
			}
			mesh.Unlock()
		}(a)
	}
}

func hosting(h http.Handler) {
	keepAwake()
	for ; ; time.Sleep(15 * time.Second) {
		listen(h)
		wires.Lock()
		var dead []string
		for id, l := range wires.on {
			if time.Since(l.seen) > 60*time.Second {
				dead = append(dead, id)
			}
		}
		wires.Unlock()
		for _, id := range dead {
			hangUp(id)
		}
	}
}

// ---- pairing ----

var pairing struct {
	sync.Mutex
	code  string
	until time.Time
	tries int
}

const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 32, nothing that looks alike

func newCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = letters[b[i]&31]
	}
	return string(b)
}

func proof(code, who, what string) string {
	slow, _ := pbkdf2.Key(sha256.New, code, []byte("hench link"), 300000, 32) // so a short code can't be guessed from a proof
	m := hmac.New(sha256.New, slow)
	io.WriteString(m, who+"|"+what)
	return hex.EncodeToString(m.Sum(nil))
}

// linkCode opens the door to one new device for ten minutes.
func linkCode(in) (any, error) {
	S.Lock()
	S.Cfg.Hosting = true
	S.save("config")
	S.Unlock()
	listen(meshDoor)
	mesh.Lock()
	addrs, problem := []string{}, mesh.err
	for a := range mesh.open {
		addrs = append(addrs, a)
	}
	mesh.Unlock()
	if len(addrs) == 0 {
		if problem != "" {
			return nil, errors.New("Hench can't accept connections here: " + problem)
		}
		return map[string]any{"addrs": addrs}, nil
	}
	pairing.Lock()
	defer pairing.Unlock()
	pairing.code, pairing.until, pairing.tries = newCode(), time.Now().Add(10*time.Minute), 0
	return map[string]any{"addrs": addrs, "code": pairing.code[:4] + "-" + pairing.code[4:], "until": pairing.until.UnixMilli()}, nil
}

type hello struct {
	Proof string `json:"proof"`
	Name  string `json:"name"`
	OS    string `json:"os"`
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Key   string `json:"key"`
}

// pair lets a device in when it proves it knows the code. The proofs cover the certificate, so a middleman can't pass them on.
func pair(w http.ResponseWriter, q *http.Request) {
	var v hello
	json.NewDecoder(io.LimitReader(q.Body, 4<<10)).Decode(&v)
	_, fp, err := cert()
	pairing.Lock()
	code := pairing.code
	live := code != "" && time.Now().Before(pairing.until) && err == nil
	ok := live && same(v.Proof, proof(code, "device", fp)) // the lock makes guesses take turns
	if live && !ok {
		if pairing.tries++; pairing.tries >= 5 {
			pairing.code = ""
		}
	}
	if ok {
		pairing.code = "" // one device per code
	}
	pairing.Unlock()
	if !ok {
		reply(w)(nil, errors.New("wrong or old code. Get a new one on the host"))
		return
	}
	key := newID() + newID() + newID()
	d := Device{ID: newID(), Hash: print256([]byte(key)), Added: time.Now().UnixMilli(), Seen: time.Now().UnixMilli()}
	S.Lock()
	d.describe(v)
	S.Cfg.Devices = append(S.Cfg.Devices, d)
	S.save("config")
	host := S.Cfg.Name
	S.Unlock()
	hub.send(map[string]any{"type": "config"})
	reply(w)(hello{ID: d.ID, Key: key, Name: host, Proof: proof(code, "host", fp+key)}, nil)
}

// describe takes a device's own word for its name and keeps names unique, since bots go by them. Call with the lock held.
func (d *Device) describe(v hello) {
	d.OS, d.Kind = clip(v.OS, 20), clip(v.Kind, 20)
	name := clip(strings.Join(strings.Fields(strings.NewReplacer("\"", "", ":", "").Replace(v.Name)), " "), 40)
	if name == "" {
		name = "Computer"
	}
	taken := map[string]bool{strings.ToLower(S.Cfg.Name): true}
	for _, o := range S.Cfg.Devices {
		if o.ID != d.ID {
			taken[strings.ToLower(o.Name)] = true
		}
	}
	base := name
	for i := 2; taken[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s %d", base, i)
	}
	if d.Name != "" && d.Name != name {
		renameRules(d.Name, name)
	}
	d.Name = name
}

// renameRules keeps "always allow" rules working after a computer gets a new name.
func renameRules(old, name string) {
	for i, r := range S.Cfg.Rules {
		head, rest, ok := strings.Cut(r.Text, ": ")
		if verb, on, y := strings.Cut(head, " on "); ok && y && on == old {
			S.Cfg.Rules[i].Text = verb + " on " + name + ": " + rest
		}
	}
}

func dropDevice(v in) (any, error) {
	S.Lock()
	for i, d := range S.Cfg.Devices {
		if d.ID == v.ID {
			S.Cfg.Devices = append(S.Cfg.Devices[:i:i], S.Cfg.Devices[i+1:]...)
			rules := []Rule{} // another computer could take the name later
			for _, r := range S.Cfg.Rules {
				if head, _, _ := strings.Cut(r.Text, ": "); !strings.HasSuffix(head, " on "+d.Name) {
					rules = append(rules, r)
				}
			}
			S.Cfg.Rules = rules
			break
		}
	}
	S.save("config")
	S.Unlock()
	hangUp(v.ID)
	hub.send(map[string]any{"type": "config"})
	return nil, nil
}

// ---- what a device may call ----

type caller struct {
	dev  string // empty for this computer's own window
	port int    // the device's local port, for browser sign-ins that come back to it
}
type callerKey struct{}

func callerOf(q *http.Request) caller { c, _ := q.Context().Value(callerKey{}).(caller); return c }

var meshDoor http.Handler

// door guards the mesh side. Apart from pairing, nothing answers without a device's key.
func door(app http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /link/line", holdLine)
	mux.HandleFunc("POST /link/ping", func(w http.ResponseWriter, q *http.Request) {
		wires.Lock()
		if l := wires.on[callerOf(q).dev]; l != nil {
			l.seen = time.Now()
		}
		wires.Unlock()
	})
	mux.HandleFunc("POST /link/done", jobAnswer)
	mux.HandleFunc("GET /link/blob", jobFile)
	mux.HandleFunc("POST /link/blob", jobFile)
	mux.HandleFunc("POST /link/move", moveIn)
	mux.HandleFunc("GET /link/update", passUpdate)
	mux.HandleFunc("POST /link/goto", func(w http.ResponseWriter, q *http.Request) {
		hub.to(callerOf(q).dev, map[string]any{"type": "goto", "chat": q.FormValue("chat")})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Origin") != "" { // browsers have no business here; a device strips this after checking it
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if q.URL.Path == "/link/pair" && q.Method == "POST" {
			pair(w, q)
			return
		}
		if q.URL.Path == "/link/hello" {
			pairing.Lock()
			live := pairing.code != "" && time.Now().Before(pairing.until)
			pairing.Unlock()
			S.Lock()
			name := S.Cfg.Name
			S.Unlock()
			if !live { // outside pairing it doesn't even say who it is
				http.NotFound(w, q)
				return
			}
			reply(w)(hello{Name: name}, nil)
			return
		}
		id, key, _ := strings.Cut(q.Header.Get("X-Hench"), ".")
		ok := false
		S.Lock()
		for _, d := range S.Cfg.Devices {
			ok = ok || d.ID == id && same(d.Hash, print256([]byte(key)))
		}
		S.Unlock()
		if !ok {
			http.Error(w, "this device isn't linked", http.StatusUnauthorized)
			return
		}
		q.Header.Del("X-Hench")
		var p int
		fmt.Sscan(q.Header.Get("X-Port"), &p)
		q = q.WithContext(context.WithValue(q.Context(), callerKey{}, caller{id, p}))
		switch path := q.URL.Path; {
		case strings.HasPrefix(path, "/link/"):
			mux.ServeHTTP(w, q)
		case path == "/open", path == "/api/open", path == "/api/show", path == "/api/quit", path == "/api/here", path == "/api/join", path == "/api/leave", path == "/api/find", path == "/api/mesh", path == "/api/update", path == "/api/voice", path == "/api/hear",
			strings.HasPrefix(path, "/mcp/"), strings.HasPrefix(path, "/hook/"):
			http.Error(w, "no", http.StatusForbidden) // those are about the computer you sit at, or only for this one
		default:
			app.ServeHTTP(w, q)
		}
	})
}

// holdLine is the open connection a device keeps. Jobs and notifications go down it, one JSON value a line.
func holdLine(w http.ResponseWriter, q *http.Request) {
	id := callerOf(q).dev
	var v hello
	if json.Unmarshal([]byte(q.FormValue("me")), &v) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	hangUp(id) // the newest connection wins
	ctx, stop := context.WithCancel(q.Context())
	defer stop()
	l := &line{out: make(chan any, 64), seen: time.Now(), stop: stop}
	wires.Lock()
	wires.on[id] = l
	wires.Unlock()
	S.Lock()
	host := S.Cfg.Name
	for i := range S.Cfg.Devices {
		if d := &S.Cfg.Devices[i]; d.ID == id {
			d.describe(v)
			d.Seen = time.Now().UnixMilli()
		}
	}
	S.save("config")
	S.Unlock()
	hub.send(map[string]any{"type": "config"})
	defer func() {
		wires.Lock()
		mine := wires.on[id] == l
		wires.Unlock()
		if mine {
			hangUp(id)
			hub.send(map[string]any{"type": "config"})
		}
	}()
	f := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	enc.Encode(map[string]any{"host": host, "version": version})
	f.Flush()
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		select {
		case v := <-l.out:
			enc.Encode(v)
		case <-beat.C:
			io.WriteString(w, "{}\n")
		case <-ctx.Done():
			return
		}
		if f.Flush() != nil {
			return
		}
	}
}

func waiting4(q *http.Request) *errand {
	wires.Lock()
	defer wires.Unlock()
	if w := wires.jobs[q.FormValue("id")]; w != nil && w.dev == callerOf(q).dev {
		return w
	}
	return nil
}

func jobAnswer(w http.ResponseWriter, q *http.Request) {
	var v jobDone
	err := json.NewDecoder(io.LimitReader(q.Body, 4<<20)).Decode(&v)
	j := waiting4(q)
	if j == nil || err != nil {
		http.Error(w, "no such job", http.StatusNotFound)
		return
	}
	select {
	case j.ch <- v:
	default:
	}
}

const fileMax = 250 << 20

// jobFile carries a file for a copy: a device posts one it was asked for, or gets one meant for it.
func jobFile(w http.ResponseWriter, q *http.Request) {
	j := waiting4(q)
	if j == nil || j.file == "" {
		http.NotFound(w, q)
		return
	}
	if q.Method == "GET" {
		http.ServeFile(w, q, j.file)
		return
	}
	if err := saveNew(j.file, http.MaxBytesReader(w, q.Body, fileMax)); err != nil {
		http.Error(w, "that didn't save; files can be up to 250 MB", http.StatusBadRequest)
	}
}

// computers is the list the window shows, this one first.
func computers() []map[string]any {
	host := map[string]any{"id": "", "name": S.Cfg.Name, "os": runtime.GOOS, "kind": S.Cfg.Kind, "online": true, "host": true}
	out := []map[string]any{host}
	for _, d := range S.Cfg.Devices {
		out = append(out, map[string]any{"id": d.ID, "name": d.Name, "os": d.OS, "kind": d.Kind, "online": online(d.ID), "seen": d.Seen})
	}
	return out
}
