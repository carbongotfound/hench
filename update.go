package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Hench gets its updates from its GitHub releases. A new version waits next to the running one until the user says yes in the
// window. Then it takes its place as soon as no bot is busy, and starts again.
//
// shortcut: trust is GitHub plus HTTPS and the file's published SHA-256, sign the releases with a key kept elsewhere if other people start using this.

var releases = "https://api.github.com/repos/carbongotfound/hench/releases/latest"

// Betas are for the maker's own computers. They sit in a private repo, so it takes that GitHub sign-in on the main computer to get
// one, and having installed one by hand to look for them at all (followBetas).
var betas = "https://api.github.com/repos/carbongotfound/hench-test/releases?per_page=20"

var assets = map[string]string{"windows": "Hench.exe", "darwin": "Hench-Mac.zip"}

type published struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name, Digest string
		URL          string `json:"url"`
	}
}

var update struct {
	sync.Mutex
	ready string // version waiting next to this one
	yes   bool   // the user wants it, and it waits for the bots to finish
	err   string
	last  time.Time
}
var checkMu sync.Mutex
var jobsOn atomic.Int32 // work the main computer is doing on this one

// newer compares versions like 2.10.0 and 2.9.1. 2.10.0-beta.2 comes after beta.1 and before 2.10.0 itself.
func newer(a, b string) bool {
	a, betaA, isA := strings.Cut(a, "-beta.")
	b, betaB, isB := strings.Cut(b, "-beta.")
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		m, n := 0, 0
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	if isA && isB {
		m, _ := strconv.Atoi(betaA)
		n, _ := strconv.Atoi(betaB)
		return m > n
	}
	return isB && !isA && a != ""
}

// newestOf looks through a list of betas for one that's newer than the finished version. Nothing if there is none.
func newestOf(list []byte, than string) (best []byte, err error) {
	var all []json.RawMessage
	if err := json.Unmarshal(list, &all); err != nil {
		return nil, err
	}
	for _, one := range all {
		var x struct {
			Tag   string `json:"tag_name"`
			Draft bool   `json:"draft"`
		}
		if json.Unmarshal(one, &x) == nil && !x.Draft && newer(strings.TrimPrefix(x.Tag, "v"), than) {
			best, than = one, strings.TrimPrefix(x.Tag, "v")
		}
	}
	return best, nil
}

// followBetas starts looking for more of them once one runs. The switch for it only shows up then.
func followBetas() {
	S.Lock()
	defer S.Unlock()
	if strings.Contains(version, "-beta.") && S.Cfg.Beta == "" {
		S.Cfg.Beta = "on"
		S.save("config")
	}
}

// installed is what gets replaced: the exe, or the whole app on a Mac.
func installed() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "darwin" {
		return exe, nil
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") || strings.Contains(app, "/AppTranslocation/") {
		return "", errors.New("move Hench into Applications so it can update itself")
	}
	return app, nil
}

func program(at string) string {
	if strings.HasSuffix(at, ".app") {
		return filepath.Join(at, "Contents", "MacOS", "Hench")
	}
	return at
}

// beside is where a new or old copy waits. It has to keep its ending, or Windows won't start it.
func beside(at, what string) string {
	ext := filepath.Ext(at)
	if ext == ".app" { // out of sight and with the same name, or macOS lists it as an app called Hench.new
		dir := filepath.Join(filepath.Dir(at), ".hench-"+what)
		os.MkdirAll(dir, 0755)
		return filepath.Join(dir, filepath.Base(at))
	}
	return strings.TrimSuffix(at, ext) + "." + what + ext
}

// versionOf starts a copy just to ask its version, so a broken download can never replace a working app.
func versionOf(at string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, program(at), "--version")
	quiet(c)
	out, _ := c.Output()
	return strings.TrimSpace(string(out))
}

// lookForUpdate fetches a newer version, if there is one, and leaves it ready.
func lookForUpdate(ctx context.Context) error {
	at, err := installed()
	if err != nil {
		return err
	}
	b, err := fromGitHub(ctx, "")
	if err != nil {
		return err
	}
	var rel published
	if err := json.Unmarshal(b, &rel); err != nil {
		return err
	}
	v := strings.TrimPrefix(rel.Tag, "v")
	update.Lock()
	have := update.ready
	update.Unlock()
	if !newer(v, version) || v == have {
		return nil
	}
	want := assets[runtime.GOOS]
	for _, a := range rel.Assets {
		if a.Name != want {
			continue
		}
		b, err := fromGitHub(ctx, a.Name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		if a.Digest != "sha256:"+hex.EncodeToString(sum[:]) {
			return errors.New("the download didn't match what GitHub published, so it was thrown away")
		}
		next := beside(at, "new")
		os.RemoveAll(next)
		if runtime.GOOS == "darwin" {
			err = unpackApp(b, next)
		} else {
			err = os.WriteFile(next, b, 0755)
		}
		if err == nil {
			if got := versionOf(next); got != v {
				err = fmt.Errorf("the new version didn't start (it said %q), so this one stays", clip(got, 40))
			}
		}
		if err != nil {
			os.RemoveAll(next)
			return err
		}
		update.Lock()
		update.ready = v
		update.Unlock()
		hub.send(map[string]any{"type": "update"})
		return nil
	}
	return errors.New("version " + v + " has no download for this computer yet")
}

// fromGitHub gets the newest release, or one of its files by name. A linked computer asks its main computer to fetch it, so only
// that one has to be signed in to GitHub.
func fromGitHub(ctx context.Context, file string) ([]byte, error) {
	if l := linked(); l != nil {
		if r, err := l.request(ctx, "GET", "/link/update?file="+url.QueryEscape(file), nil); err == nil {
			defer r.Body.Close()
			if r.StatusCode == 200 {
				return io.ReadAll(io.LimitReader(r.Body, 200<<20))
			}
		}
	}
	key := "" // anyone can read a public repo, and an expired key would only get in the way
	b, err := download(ctx, releases, "application/vnd.github+json", key, 1<<20)
	if err == errKey {
		if key = gitHubKey(); key != "" {
			b, err = download(ctx, releases, "application/vnd.github+json", key, 1<<20)
		}
	}
	S.Lock()
	beta := S.Cfg.Beta == "on" && S.Cfg.Link == nil // a linked one that can't reach its main computer waits for it
	S.Unlock()
	if beta && err == nil {
		var done published
		json.Unmarshal(b, &done)
		finished := strings.TrimPrefix(done.Tag, "v")
		var one []byte
		k := gitHubKey()
		if k == "" {
			err = errKey
		} else if list, e := download(ctx, betas, "application/vnd.github+json", k, 8<<20); e != nil {
			err = e
		} else {
			one, err = newestOf(list, finished)
		}
		if one != nil {
			b, key = one, k
		}
		if newer(finished, version) { // that one never has to wait for the betas to work
			err = nil
		}
	}
	if err != nil || file == "" {
		return b, err
	}
	var rel published
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, err
	}
	for _, a := range rel.Assets {
		if a.Name == file {
			return download(ctx, a.URL, "application/octet-stream", key, 200<<20)
		}
	}
	return nil, errors.New("GitHub has no " + file)
}

// passUpdate is the main computer's side of that.
func passUpdate(w http.ResponseWriter, q *http.Request) {
	b, err := fromGitHub(q.Context(), q.FormValue("file"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Write(b)
}

var errKey = errors.New("GitHub wants a key first, because the code is private")

// gitHubKey is the one the user pasted, or else what GitHub's own tool is signed in with. It only ever goes to GitHub.
func gitHubKey() string {
	S.Lock()
	k := unseal(S.Cfg.GitKey)
	S.Unlock()
	if gh := findCLI("gh"); k == "" && gh != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, gh, "auth", "token", "--hostname", "github.com")
		quiet(c)
		out, _ := c.Output()
		k = strings.TrimSpace(string(out))
	}
	return k
}

func download(ctx context.Context, from, accept, key string, limit int64) ([]byte, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", from, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "Hench/"+version)
	q.Header.Set("Accept", accept)
	if key != "" {
		q.Header.Set("Authorization", "Bearer "+key) // Go drops this when GitHub passes the download on to its file server
	}
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, errors.New("couldn't reach GitHub")
	}
	defer res.Body.Close()
	if res.StatusCode == 429 || res.StatusCode == 403 && res.Header.Get("X-RateLimit-Remaining") == "0" {
		return nil, errors.New("GitHub is busy, trying again later")
	}
	if res.StatusCode == 404 || res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, errKey
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub answered %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("that download is far too big")
	}
	return b, err
}

// unpackApp uses the Mac's own tool, which keeps the signature and the run permission.
func unpackApp(zip []byte, to string) error {
	dir, err := os.MkdirTemp(filepath.Dir(to), ".hench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	f := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(f, zip, 0600); err != nil {
		return err
	}
	if out, err := exec.Command("/usr/bin/ditto", "-xk", f, dir).CombinedOutput(); err != nil {
		return errors.New(clip(string(out), 200))
	}
	return os.Rename(filepath.Join(dir, "Hench.app"), to)
}

// swap puts next in the place of at, and puts everything back if that fails halfway.
func swap(at, next string) error {
	old := beside(at, "old")
	os.RemoveAll(old)
	if err := os.Rename(at, old); err != nil {
		return err
	}
	if err := os.Rename(next, at); err != nil {
		return errors.Join(err, os.Rename(old, at))
	}
	return nil
}

// undo puts the version before this one back after a swap.
func undo(at string) error {
	bad := beside(at, "new")
	return errors.Join(os.Rename(at, bad), os.Rename(beside(at, "old"), at), os.RemoveAll(bad))
}

// takeUpdate swaps the waiting version in and starts it. This process then quits.
func takeUpdate() error {
	update.Lock()
	defer update.Unlock()
	update.yes = false
	if update.ready == "" {
		return nil
	}
	at, err := installed()
	if err != nil {
		return err
	}
	if err := swap(at, beside(at, "new")); err != nil {
		return err
	}
	update.ready = ""
	if err := startAgain(at, hub.windows("")+int(awayWindows.Load()) > 0); err != nil {
		return errors.Join(err, undo(at))
	}
	go quit()
	return nil
}

func startAgain(at string, show bool) error {
	args := []string{"--after"}
	if runtime.GOOS == "darwin" {
		args = append(args, "--serve")
	}
	if !show {
		args = append(args, "--hidden")
	}
	c := exec.Command(program(at), args...)
	alone(c)
	return c.Start()
}

func keepUpdated() {
	at, err := installed()
	if err == nil {
		time.AfterFunc(20*time.Second, func() { // the last version may still be closing
			os.RemoveAll(beside(at, "old"))
			if app, ok := strings.CutSuffix(at, ".app"); ok { // where they were up to 0.2.0-beta.1
				os.RemoveAll(app + ".old.app")
				os.RemoveAll(app + ".new.app")
			}
		})
		intoDock(at)
	}
	noteVersion()
	followBetas()
	if S.Cfg.Autostart {
		setAutostart(true) // it may have moved since
	}
	wait := 15 * time.Second
	for {
		time.Sleep(wait)
		wait = time.Minute
		update.Lock()
		since := time.Since(update.last)
		update.Unlock()
		if since > time.Hour || since > 10*time.Minute && hub.windows("")+int(awayWindows.Load()) > 0 {
			checkNow()
			follow()
		}
	}
}

// follow gives a linked computer the version its main computer already runs. The user said yes to that one, and once is enough.
func follow() {
	road.Lock()
	theirs := road.ver
	road.Unlock()
	update.Lock()
	ready := update.ready
	update.Unlock()
	if linked() != nil && follows(ready, theirs, version) {
		updateAction(in{Do: "now"})
	}
}

// follows is a no to anything newer than what the main computer has: nobody said yes to that yet.
func follows(ready, theirs, ours string) bool {
	return ready != "" && ready == theirs && newer(theirs, ours)
}

func checkNow() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	checkMu.Lock() // two at once would unpack into the same place
	err := lookForUpdate(ctx)
	checkMu.Unlock()
	update.Lock()
	defer update.Unlock()
	update.last, update.err = time.Now(), ""
	if err != nil {
		update.err = err.Error()
	}
	return err
}

func working() bool {
	runMu.Lock()
	defer runMu.Unlock()
	return len(runs) > 0 || jobsOn.Load() > 0
}

// afterBots installs once every bot is done. One may hand over to the next, so it has to stay quiet for a moment.
func afterBots() {
	hub.send(map[string]any{"type": "update"})
	for quiet := 0; quiet < 4; quiet++ {
		time.Sleep(500 * time.Millisecond)
		if working() {
			quiet = -1
		}
	}
	if err := takeUpdate(); err != nil {
		update.Lock()
		update.err = err.Error()
		update.Unlock()
		hub.send(map[string]any{"type": "update"})
	}
}

func updateAction(v in) (any, error) {
	if v.Do == "now" {
		update.Lock()
		defer update.Unlock()
		if update.ready == "" {
			return nil, errors.New("no update found yet, try again in a minute")
		}
		if !update.yes {
			update.yes = true
			go afterBots()
		}
		return nil, nil
	}
	err := checkNow()
	update.Lock()
	defer update.Unlock()
	return map[string]any{"ready": update.ready}, err
}

// alreadyRunning asks a running copy to show its window. An older one is told to quit instead, so opening a new download just works.
func alreadyRunning(c Config) bool {
	ask := func(method, path string, v any) bool {
		q, _ := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", c.Port, path), bytes.NewBufferString("{}"))
		q.AddCookie(&http.Cookie{Name: "hench", Value: c.Token})
		res, err := (&http.Client{Timeout: 3 * time.Second}).Do(q)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v) == nil
	}
	var has struct{ Version string }
	if !ask("GET", "/api/here", &has) {
		return false
	}
	// shortcut: before the launch the numbers went up to 2.6, so a 2.x counts as older. Drop this before Hench itself gets to 2.0.
	if (newer(version, has.Version) || strings.HasPrefix(has.Version, "2.")) && ask("POST", "/api/quit", new(any)) {
		gone(func() bool { return !ask("GET", "/api/here", &has) })
		return false
	}
	return ask("POST", "/api/show", new(any))
}

// gone waits a moment for the copy before this one to finish closing.
func gone(closed func() bool) {
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end) && !closed(); {
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
}
