package main

// Phones. The same window as everywhere, on a phone's home screen: nothing runs there, it only shows what this computer sends.
// Tailscale gives it an https address that only the user's own devices reach (tailscale serve) and passes it on to a door of its own
// on 127.0.0.1. iPhones only allow notifications over https, and Meshnet has no certificates, so this is Tailscale only.

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const phoneRoadPort = 4648 // on Tailscale's side, next to linkPort, so nothing the user serves on 443 gets replaced

type Phone struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Hash  string   `json:"hash"` // of its key
	Added int64    `json:"added"`
	Seen  int64    `json:"seen"`
	Push  *PushSub `json:"push,omitempty"`
}

// PushSub is where Apple or Google takes notifications for one phone, and the keys only that phone can open them with.
type PushSub struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

const phoneDev = "phone:" // in front of a phone's id wherever a device's id goes, since bots can't work on a phone

func isPhone(dev string) bool { return strings.HasPrefix(dev, phoneDev) }

// ---- the way in ----

var phoneDoor struct {
	sync.Mutex
	app  http.Handler
	open net.Listener
}

// openPhoneDoor listens on 127.0.0.1 for what Tailscale passes on. The port stays the same, because Tailscale remembers it.
func openPhoneDoor() (int, error) {
	phoneDoor.Lock()
	defer phoneDoor.Unlock()
	if phoneDoor.open != nil {
		return phoneDoor.open.Addr().(*net.TCPAddr).Port, nil
	}
	S.Lock()
	want := S.Cfg.PhonePort
	S.Unlock()
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", want))
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return 0, err
		}
	}
	got := l.Addr().(*net.TCPAddr).Port
	S.Lock()
	S.Cfg.PhonePort = got
	S.save("config")
	S.Unlock()
	phoneDoor.open = l
	srv := &http.Server{Handler: phoneSide(phoneDoor.app), ReadHeaderTimeout: 10 * time.Second, ErrorLog: silent}
	go srv.Serve(l)
	return got, nil
}

// phonesUp opens the way again after a start, and keeps trying while Tailscale is still waking up.
func phonesUp() {
	for wait := 5 * time.Second; ; wait = min(wait*2, 5*time.Minute) {
		S.Lock()
		want := len(S.Cfg.Phones) > 0 && S.Cfg.Link == nil
		S.Unlock()
		if !want {
			return
		}
		if _, err := openPhoneDoor(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			_, _, err = phoneRoad(ctx)
			cancel()
			if err == nil {
				return
			}
		}
		time.Sleep(wait)
	}
}

func tailscale(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, findCLI("tailscale"), args...)
	c.WaitDelay = time.Second
	c.Env = append(os.Environ(), "TAILSCALE_BE_CLI=1") // the Mac app is its own command, and otherwise may open a window instead
	quiet(c)
	return c
}

var visitTailscale = regexp.MustCompile(`https://login\.tailscale\.com/\S+`)

// phoneRoad has Tailscale carry an https address to the phone door. visit is a page where the user has to allow that first.
func phoneRoad(ctx context.Context) (host, visit string, err error) {
	S.Lock()
	here := S.Cfg.Name
	S.Unlock()
	if findCLI("tailscale") == "" {
		return "", "", errors.New("Tailscale isn't installed on " + here + ". A phone needs it, Meshnet can't do this one")
	}
	out, err := tailscale(ctx, "status", "--json").Output()
	var st struct {
		BackendState string
		Self         struct{ DNSName string }
		CertDomains  []string
	}
	if json.Unmarshal(out, &st) != nil || st.BackendState != "Running" || st.Self.DNSName == "" {
		return "", "", errors.New("Tailscale is off on " + here + ". Turn it on there, then try again")
	}
	local, err := openPhoneDoor()
	if err != nil {
		return "", "", err
	}
	ask, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	c := tailscale(ask, "serve", "--bg", fmt.Sprintf("--https=%d", phoneRoadPort), fmt.Sprintf("http://127.0.0.1:%d", local))
	r, w := io.Pipe()
	c.Stdout, c.Stderr = w, w
	if err := c.Start(); err != nil {
		return "", "", err
	}
	said := ""
	read := make(chan struct{})
	go func() { // when it isn't allowed yet it prints a page to visit and waits there for good
		defer close(read)
		for s := bufio.NewScanner(r); s.Scan(); {
			said += s.Text() + "\n"
			if u := visitTailscale.FindString(s.Text()); u != "" {
				visit = u
				stop()
			}
		}
		io.Copy(io.Discard, r)
	}()
	err = c.Wait()
	w.Close()
	<-read
	if visit != "" {
		return "", visit, nil
	}
	if err != nil {
		return "", "", errors.New("Tailscale said no: " + clip(oneLine(strings.TrimSpace(said+" "+err.Error())), 240))
	}
	if len(st.CertDomains) == 0 {
		if out, _ := tailscale(ctx, "status", "--json").Output(); json.Unmarshal(out, &st) == nil && len(st.CertDomains) == 0 {
			return "", "https://login.tailscale.com/admin/dns", nil // HTTPS certificates are off for the whole network
		}
	}
	host = fmt.Sprintf("%s:%d", strings.ToLower(strings.TrimSuffix(st.Self.DNSName, ".")), phoneRoadPort)
	S.Lock()
	if S.Cfg.PhoneHost != host {
		S.Cfg.PhoneHost = host
		S.save("config")
	}
	S.Unlock()
	return host, "", nil
}

// ---- pairing ----

var phonePair struct {
	sync.Mutex
	code  string
	until time.Time
	tries int
}

// phoneAction is what the window does about phones. A phone itself may only touch what's its own.
func phoneAction(v in) (any, error) {
	own := strings.TrimPrefix(v.from.dev, phoneDev)
	if isPhone(v.from.dev) {
		if v.Do == "add" || v.Do == "drop" && v.ID != own {
			return nil, errors.New("do that on one of your computers")
		}
	}
	switch v.Do {
	case "add":
		host, visit, err := phoneRoad(v.ctx)
		if err != nil {
			return nil, err
		}
		if visit != "" {
			return map[string]string{"visit": visit}, nil
		}
		go func() { // the certificate comes with the first visit and takes a while, so that visit is this one
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			q, _ := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/phone", nil)
			if r, err := http.DefaultClient.Do(q); err == nil {
				r.Body.Close()
			}
		}()
		phonePair.Lock()
		defer phonePair.Unlock()
		phonePair.code, phonePair.until, phonePair.tries = newCode(), time.Now().Add(20*time.Minute), 0
		return map[string]string{"url": "https://" + host + "/phone?c=" + phonePair.code, "code": phonePair.code[:4] + "-" + phonePair.code[4:]}, nil
	case "drop":
		S.Lock()
		S.Cfg.Phones = slices.DeleteFunc(S.Cfg.Phones, func(p Phone) bool { return p.ID == v.ID })
		none := len(S.Cfg.Phones) == 0
		if none {
			S.Cfg.PushKey = ""
		}
		S.save("config")
		S.Unlock()
		hub.kick(phoneDev + v.ID)
		hub.send(map[string]any{"type": "config"})
		if none {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				tailscale(ctx, "serve", fmt.Sprintf("--https=%d", phoneRoadPort), "off").Run()
			}()
		}
		return nil, nil
	case "push": // it allowed notifications, or took that back
		var sub *PushSub
		if v.Text != "" {
			sub = &PushSub{}
			if json.Unmarshal([]byte(v.Text), sub) != nil || sub.check() != nil {
				return nil, errors.New("this phone gave an address for notifications that doesn't work")
			}
		}
		defer hub.send(map[string]any{"type": "config"})
		return nil, setPhone(own, func(p *Phone) { p.Push = sub })
	case "test":
		S.Lock()
		var to *PushSub
		for _, p := range S.Cfg.Phones {
			if p.ID == v.ID || v.ID == "" && p.ID == own {
				to = p.Push
			}
		}
		S.Unlock()
		if to == nil {
			return nil, errors.New("notifications aren't on yet on that phone")
		}
		time.Sleep(min(max(time.Duration(v.N), 0), 10) * time.Second) // time to lock the phone, and then it's not listening anymore
		return nil, to.send(context.WithoutCancel(v.ctx), "Guv", "This is what it looks like when we need you.", "")
	}
	return nil, errors.New("unknown action")
}

func setPhone(id string, do func(*Phone)) error {
	S.Lock()
	defer S.Unlock()
	for i := range S.Cfg.Phones {
		if S.Cfg.Phones[i].ID == id {
			do(&S.Cfg.Phones[i])
			S.save("config")
			return nil
		}
	}
	return errors.New("no such phone")
}

// phoneIn lets one phone in per code. It's called from the home screen app itself: that has cookies of its own, not Safari's.
func phoneIn(w http.ResponseWriter, q *http.Request) {
	var v struct{ Code string }
	json.NewDecoder(io.LimitReader(q.Body, 4<<10)).Decode(&v)
	code := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(v.Code))
	phonePair.Lock()
	live := phonePair.code != "" && time.Now().Before(phonePair.until)
	ok := live && same(phonePair.code, code)
	if live && !ok && len(code) == 8 {
		if phonePair.tries++; phonePair.tries >= 5 {
			phonePair.code = ""
		}
	}
	if ok {
		phonePair.code = ""
	}
	phonePair.Unlock()
	if !ok {
		reply(w)(nil, errors.New("That code is wrong, used or too old."))
		return
	}
	name, key := "Phone", newID()+newID()+newID()
	for _, k := range []string{"iPhone", "iPad", "Android"} {
		if strings.Contains(q.UserAgent(), k) {
			name = map[string]string{"Android": "Android phone"}[k]
			if name == "" {
				name = k
			}
			break
		}
	}
	now := time.Now().UnixMilli()
	p := Phone{ID: newID(), Hash: print256([]byte(key)), Added: now, Seen: now}
	S.Lock()
	p.Name = name
	for i := 2; slices.ContainsFunc(S.Cfg.Phones, func(o Phone) bool { return o.Name == p.Name }); i++ {
		p.Name = fmt.Sprintf("%s %d", name, i)
	}
	S.Cfg.Phones = append(S.Cfg.Phones, p)
	S.save("config")
	S.Unlock()
	hub.send(map[string]any{"type": "config"})
	http.SetCookie(w, &http.Cookie{Name: "henchphone", Value: p.ID + "." + key, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 400 * 24 * 3600})
	reply(w)(map[string]string{"name": p.Name}, nil)
}

func phoneOf(q *http.Request) *Phone {
	c, err := q.Cookie("henchphone")
	if err != nil {
		return nil
	}
	id, key, _ := strings.Cut(c.Value, ".")
	S.Lock()
	defer S.Unlock()
	for _, p := range S.Cfg.Phones {
		if p.ID == id && same(p.Hash, print256([]byte(key))) {
			return &p
		}
	}
	return nil
}

// What a phone may see before it's let in: how to get in. The rest of the page is the same for everyone, but it has no business there.
var phoneOpen = map[string]bool{"/phone.js": true, "/lib.js": true, "/avatar.js": true, "/scene.js": true, "/crew.js": true, "/app.css": true, "/touch.png": true, "/icon.png": true, "/name.woff2": true, "/sans.woff2": true, "/mono.woff2": true, "/sw.js": true}

var phoneCode = regexp.MustCompile(`^[A-Z2-9]{8}$`)

func phoneSide(app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		S.Lock()
		host := S.Cfg.PhoneHost
		S.Unlock()
		if host == "" || !strings.EqualFold(q.Host, host) || q.Header.Get("Origin") != "" && q.Header.Get("Origin") != "https://"+host { // no other page, and nothing on this computer that guessed the port
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		if linked() != nil { // the bots moved to another computer, and so has the phone
			http.Error(w, "The bots live on another computer now. Add this phone there: Settings, Devices, Add a phone.", http.StatusServiceUnavailable)
			return
		}
		path, p := q.URL.Path, phoneOf(q)
		q = q.WithContext(context.WithValue(q.Context(), callerKey{}, caller{}))
		switch {
		case path == "/phone" && q.Method == "GET":
			if p != nil { // the home screen icon always opens this one
				http.Redirect(w, q, "/", http.StatusFound)
				return
			}
			page, _ := ui.ReadFile("ui/phone.html")
			if c := q.FormValue("c"); phoneCode.MatchString(c) { // the icon takes the code along
				page = []byte(strings.Replace(string(page), "/phone.webmanifest", "/phone.webmanifest?c="+c, 1))
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", pagePolicy)
			w.Write(page)
			return
		case path == "/phone/in" && q.Method == "POST":
			phoneIn(w, q)
			return
		case path == "/phone.webmanifest":
			to := "/phone"
			if c := q.FormValue("c"); phoneCode.MatchString(c) {
				to += "?c=" + c
			}
			w.Header().Set("Content-Type", "application/manifest+json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(map[string]any{"id": "/", "name": "Hench", "short_name": "Hench", "start_url": to, "scope": "/", "display": "standalone", "background_color": "#17181b", "theme_color": "#0d1533",
				"icons": []map[string]string{{"src": "/touch.png", "sizes": "512x512", "type": "image/png", "purpose": "any maskable"}}})
			return
		case p == nil && q.Method == "GET" && phoneOpen[path]:
			app.ServeHTTP(w, q)
			return
		case p == nil && path == "/":
			http.Redirect(w, q, "/phone", http.StatusFound)
			return
		case p == nil:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"error":"this phone isn't linked anymore","out":true}`)
			return
		}
		switch path {
		case "/open", "/oauth", "/api/open", "/api/show", "/api/quit", "/api/join", "/api/leave", "/api/find", "/api/mesh", "/api/update", "/api/code", "/api/drop":
			http.Error(w, "no", http.StatusForbidden) // about the computer you sit at, or about letting others in
			return
		case "/api/here":
			if q.Method != "GET" {
				http.Error(w, "no", http.StatusForbidden)
				return
			}
			_, pub, _ := pushKey() // without one everything but notifications works
			S.Lock()
			h := map[string]any{"phone": true, "name": p.Name, "kind": "phone", "os": "phone", "version": version, "host": S.Cfg.Name, "hostVersion": version, "follows": true, "bots": len(S.Bots), "push": p.Push != nil, "pushKey": pub}
			S.Unlock()
			reply(w)(h, nil)
			return
		case "/api/events":
			if time.Since(time.UnixMilli(p.Seen)) > time.Minute {
				setPhone(p.ID, func(p *Phone) { p.Seen = time.Now().UnixMilli() })
			}
		}
		if strings.HasPrefix(path, "/mcp/") || strings.HasPrefix(path, "/hook/") {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		app.ServeHTTP(w, q.WithContext(context.WithValue(q.Context(), callerKey{}, caller{dev: phoneDev + p.ID})))
	})
}

// ---- notifications ----

var pushClient = public // it refuses private addresses, and the address comes from outside

var b64 = base64.RawURLEncoding

// pushKey is what Apple and Google know this Hench by. Made once.
func pushKey() (*ecdsa.PrivateKey, string, error) {
	seal("x") // the first one asks the keychain, and nothing should wait for that with the lock held
	S.Lock()
	defer S.Unlock()
	if raw, err := b64.DecodeString(unseal(S.Cfg.PushKey)); err == nil && len(raw) == 32 {
		if k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw); err == nil {
			pub, err := k.PublicKey.Bytes()
			return k, b64.EncodeToString(pub), err
		}
	}
	if S.Cfg.PushKey != "" { // a keychain that's locked for a moment is no reason to make every phone ask again
		return nil, "", errors.New("couldn't open the key for notifications on this computer")
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	raw, err := k.Bytes()
	if err != nil {
		return nil, "", err
	}
	if S.Cfg.PushKey = seal(b64.EncodeToString(raw)); S.Cfg.PushKey == "" {
		return nil, "", errors.New("couldn't lock the key for notifications away on this computer")
	}
	for i := range S.Cfg.Phones { // those were made for the old key
		S.Cfg.Phones[i].Push = nil
	}
	S.save("config")
	pub, err := k.PublicKey.Bytes()
	return k, b64.EncodeToString(pub), err
}

func (s *PushSub) check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("not an https address")
	}
	_, err = s.lock([]byte("x"))
	return err
}

func unb64(s string) []byte { b, _ := b64.DecodeString(strings.TrimRight(s, "=")); return b }

func (s *PushSub) lock(text []byte) ([]byte, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return s.lockWith(text, k, salt)
}

// lockWith encrypts for that one phone (RFC 8291), so Apple only carries it and can't read it.
func (s *PushSub) lockWith(text []byte, mine *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	theirs, err := ecdh.P256().NewPublicKey(unb64(s.Keys.P256dh))
	if err != nil {
		return nil, err
	}
	auth := unb64(s.Keys.Auth)
	if len(auth) != 16 {
		return nil, errors.New("bad key")
	}
	secret, err := mine.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	pub := mine.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, secret, auth, "WebPush: info\x00"+string(theirs.Bytes())+string(pub), 32)
	if err != nil {
		return nil, err
	}
	key, err1 := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, err2 := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, err3 := aes.NewCipher(key)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(append(out, byte(len(pub))), pub...)
	return gcm.Seal(out, nonce, append(append([]byte{}, text...), 2), nil), nil
}

var errGone = errors.New("that phone took its permission back")

func (s *PushSub) send(ctx context.Context, title, text, chat string) error {
	k, pub, err := pushKey()
	if err != nil {
		return err
	}
	S.Lock()
	host := S.Cfg.PhoneHost
	S.Unlock()
	note := map[string]any{"title": title, "body": text, "navigate": "https://" + host + "/#" + chat}
	if chat != "" {
		note["tag"] = chat // a newer one from the same chat takes its place
	}
	b, _ := json.Marshal(map[string]any{"web_push": 8030, "notification": note}) // newer iPhones show this one without waking the page's code
	body, err := s.lock(b)
	if err != nil {
		return err
	}
	u, err := url.Parse(s.Endpoint)
	if err != nil {
		return err
	}
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": time.Now().Add(12 * time.Hour).Unix(), "sub": "https://github.com/carbongotfound/hench"})
	jwt := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(jwt))
	r, sg, err := ecdsa.Sign(rand.Reader, k, sum[:])
	if err != nil {
		return err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sg.FillBytes(sig[32:])
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, "POST", s.Endpoint, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	q.Header.Set("Authorization", "vapid t="+jwt+"."+b64.EncodeToString(sig)+", k="+pub)
	q.Header.Set("Content-Encoding", "aes128gcm")
	q.Header.Set("Content-Type", "application/octet-stream")
	q.Header.Set("TTL", "86400") // a phone that's off gets it when it's back, for a day
	q.Header.Set("Urgency", "high")
	res, err := pushClient.Do(q)
	if err != nil {
		return fmt.Errorf("Couldn't reach %s, which delivers it. Is your main computer online?", u.Host)
	}
	defer res.Body.Close()
	said, _ := io.ReadAll(io.LimitReader(res.Body, 2<<10))
	switch {
	case res.StatusCode == 404 || res.StatusCode == 410:
		return errGone
	case res.StatusCode >= 300:
		return fmt.Errorf("%s said %d %s", u.Host, res.StatusCode, clip(oneLine(string(said)), 160))
	}
	return nil
}

// pushAll sends to every phone that allowed it, and says whether there was one.
func pushAll(title, text, chat string) bool {
	S.Lock()
	phones := slices.Clone(S.Cfg.Phones)
	S.Unlock()
	any := false
	for _, p := range phones {
		if p.Push == nil {
			continue
		}
		any = true
		go func() {
			if errors.Is(p.Push.send(context.Background(), title, text, chat), errGone) {
				setPhone(p.ID, func(now *Phone) {
					if now.Push != nil && now.Push.Endpoint == p.Push.Endpoint {
						now.Push = nil
					}
				})
			}
		}()
	}
	return any
}
