package main

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The example from RFC 8291, down to the last byte. A phone drops what's locked wrongly without saying so.
func TestPushLock(t *testing.T) {
	s := &PushSub{}
	s.Keys.P256dh, s.Keys.Auth = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", "BTBZMqHH6r4Tts7J_aSIgg"
	k, err := ecdh.P256().NewPrivateKey(unb64("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.lockWith([]byte("When I grow up, I want to be a watermelon"), k, unb64("DGv6ra1nlYgDCS1FRnbzlw"))
	if want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"; err != nil || b64.EncodeToString(got) != want {
		t.Fatalf("%v\n%s", err, b64.EncodeToString(got))
	}
}

func ourPhone(t *testing.T, endpoint string) *Phone {
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	p := Phone{ID: "ph", Name: "iPhone", Push: &PushSub{Endpoint: endpoint}}
	p.Push.Keys.P256dh, p.Push.Keys.Auth = b64.EncodeToString(k.PublicKey().Bytes()), b64.EncodeToString(make([]byte, 16))
	S.Cfg.Phones, S.Cfg.PhoneHost = []Phone{p}, "mini.tail.ts.net:4648"
	return &p
}

func TestPush(t *testing.T) {
	_, b := setup(t, nil)
	status, hits := 201, make(chan *http.Request, 9)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		io.Copy(io.Discard, q.Body)
		w.WriteHeader(status)
		hits <- q
	}))
	defer srv.Close()
	was := pushClient
	pushClient = srv.Client()
	defer func() { pushClient = was }()
	if _, _, err := pushKey(); err != nil { // the first key clears what was there before
		t.Fatal(err)
	}
	p := ourPhone(t, srv.URL+"/x")
	if err := p.Push.send(context.Background(), "Guv", "Done", b.ID); err != nil {
		t.Fatal(err)
	}
	q := <-hits
	jwt, pub, _ := strings.Cut(strings.TrimPrefix(q.Header.Get("Authorization"), "vapid t="), ", k=")
	part := strings.Split(jwt, ".")
	k, kpub, _ := pushKey()
	sum, sig := sha256.Sum256([]byte(part[0]+"."+part[1])), unb64(part[2])
	if pub != kpub || !ecdsa.Verify(&k.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("signed wrong")
	}
	var c struct {
		Aud string
		Exp int64
	}
	json.Unmarshal(unb64(part[1]), &c)
	if c.Aud != srv.URL || c.Exp > time.Now().Add(24*time.Hour).Unix() || q.Header.Get("Content-Encoding") != "aes128gcm" {
		t.Fatal(c, q.Header)
	}

	came := func() bool {
		select {
		case <-hits:
			return true
		case <-time.After(400 * time.Millisecond):
			return false
		}
	}
	S.Cfg.Notify = true
	w := make(chan []byte, 200)
	at := func(dev, chat string, ago time.Duration) {
		hub.mu.Lock()
		hub.clients[w], hub.last, hub.views[dev] = dev, phoneDev+"ph", view{chat, true, time.Now().Add(-ago)}
		hub.mu.Unlock()
	}
	defer func() {
		hub.mu.Lock()
		delete(hub.clients, w)
		delete(hub.views, "pc")
		delete(hub.views, phoneDev+"ph")
		hub.last = ""
		hub.mu.Unlock()
	}()
	for _, x := range []struct {
		what, dev, chat string
		ago             time.Duration
		want            bool
	}{
		{"at the computer, in another chat", "pc", "other", 0, false},
		{"a window left open on a computer", "pc", b.ID, 9 * time.Minute, true},
		{"looking at it on the phone", phoneDev + "ph", b.ID, 0, false},
		{"the phone was put away", phoneDev + "ph", b.ID, time.Minute, true},
	} {
		at(x.dev, x.chat, x.ago)
		notify(b, b.ID, "Done", "done")
		if got := came(); got != x.want {
			t.Errorf("%s: sent %v", x.what, got)
		}
	}
	b.Muted = true
	if notify(b, b.ID, "Done", "done"); came() {
		t.Error("a muted bot rang")
	}
	b.Muted, status = false, 410
	notify(b, b.ID, "Done", "done")
	came()
	for i := 0; i < 50 && S.Cfg.Phones[0].Push != nil; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if S.Cfg.Phones[0].Push != nil {
		t.Error("it keeps sending to a phone that took it back")
	}
}

// The whole way in, with a pretend Tailscale: what a phone may see before, how it's let in, what it may do, and out again.
func TestPhoneDoor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the pretend Tailscale is a shell script")
	}
	_, b := setup(t, nil)
	dir := t.TempDir()
	S.Cfg.Name, S.Cfg.PhonePort = "Mac mini", 0
	fake := func(body string) {
		os.WriteFile(filepath.Join(dir, "tailscale"), []byte("#!/bin/sh\necho \"$@\" >> "+dir+"/said\n"+body), 0o755)
	}
	t.Setenv("HENCH_TAILSCALE", filepath.Join(dir, "tailscale"))
	on := `[ "$1" = status ] && { echo '{"BackendState":"Running","Self":{"DNSName":"Mini.tail1.ts.net."},"CertDomains":["mini.tail1.ts.net"]}'; exit; }` + "\n"
	phoneDoor.app, phoneDoor.open = routes(), nil
	defer func() { phoneDoor.open.Close(); phoneDoor.open = nil }()

	fake(`echo '{"BackendState":"Stopped"}'`)
	if _, err := phoneAction(in{ctx: context.Background(), Do: "add"}); err == nil || !strings.Contains(err.Error(), "Tailscale is off on Mac mini") {
		t.Fatal(err)
	}
	fake(on + `echo "Serve is not enabled on your tailnet."; echo "         https://login.tailscale.com/f/serve?node=abc"; exec sleep 60`)
	start := time.Now()
	r, err := phoneAction(in{ctx: context.Background(), Do: "add"})
	if err != nil || r.(map[string]string)["visit"] != "https://login.tailscale.com/f/serve?node=abc" || time.Since(start) > 5*time.Second {
		t.Fatal(r, err, time.Since(start))
	}
	fake(on + "exit 0")
	r, err = phoneAction(in{ctx: context.Background(), Do: "add"})
	if err != nil {
		t.Fatal(err)
	}
	link := r.(map[string]string)["url"]
	addr, code, _ := strings.Cut(link, "?c=")
	if addr != "https://mini.tail1.ts.net:4648/phone" || len(code) != 8 {
		t.Fatal(link)
	}

	door, key := phoneSide(phoneDoor.app), ""
	ask := func(method, path, body string, set ...string) (int, string) {
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Host = "mini.tail1.ts.net:4648"
		q.Header.Set("Origin", "https://"+q.Host)
		q.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)")
		if key != "" {
			q.Header.Set("Cookie", key)
		}
		for i := 0; i < len(set); i += 2 {
			if q.Header.Set(set[i], set[i+1]); set[i] == "Host" {
				q.Host = set[i+1]
			}
		}
		w := httptest.NewRecorder()
		door.ServeHTTP(w, q)
		for _, c := range w.Result().Cookies() {
			if c.Name == "henchphone" && (!c.HttpOnly || !c.Secure) {
				t.Error("the key is out in the open")
			}
			key = c.Name + "=" + c.Value
		}
		return w.Code, w.Body.String()
	}
	no := func(what string, want int, method, path string, set ...string) {
		t.Helper()
		if got, body := ask(method, path, "{}", set...); got != want {
			t.Errorf("%s: %d %s", what, got, clip(body, 200))
		}
	}
	no("no key", 401, "GET", "/api/state")
	no("no key, files", 401, "GET", "/file?chat="+b.ID)
	no("this computer's own key doesn't count here", 401, "GET", "/api/state", "Cookie", "hench="+S.Cfg.Token)
	no("the app without a key", 302, "GET", "/")
	no("another address", 403, "GET", "/phone", "Host", "evil.com")
	no("another page", 403, "POST", "/phone/in", "Origin", "https://evil.com")
	no("the page that lets it in", 200, "GET", "/phone")
	if _, m := ask("GET", "/phone.webmanifest?c="+code, ""); !strings.Contains(m, `"/phone?c=`+code+`"`) {
		t.Error(m)
	}
	if n, _ := ask("POST", "/phone/in", `{"code":"AAAAAAAA"}`); n == 200 || key != "" {
		t.Fatal("a wrong code got in")
	}
	if n, s := ask("POST", "/phone/in", `{"code":"`+strings.ToLower(code[:4])+"-"+code[4:]+`"}`); n != 200 || key == "" || !strings.Contains(s, "iPhone") {
		t.Fatal(n, s)
	}
	mine := key
	key = ""
	if n, _ := ask("POST", "/phone/in", `{"code":"`+code+`"}`); n == 200 {
		t.Fatal("a code worked twice")
	}
	key = mine
	no("the icon goes straight in", 302, "GET", "/phone")
	n, s := ask("GET", "/api/state", "")
	if n != 200 || !strings.Contains(s, b.ID) || strings.Contains(s, S.Cfg.Phones[0].Hash) || strings.Contains(s, S.Cfg.PushKey) && S.Cfg.PushKey != "" || strings.Contains(s, S.Cfg.Token) {
		t.Fatal(n, clip(s, 400))
	}
	if _, s := ask("GET", "/api/here", ""); !strings.Contains(s, `"phone":true`) || !strings.Contains(s, `"pushKey":"B`) {
		t.Error(s)
	}
	for _, p := range []string{"/api/quit", "/api/code", "/api/join", "/api/leave", "/api/update", "/api/open", "/api/drop", "/api/here", "/hook/x", "/mcp/x"} {
		no(p, 403, "POST", p)
	}
	if n, s := ask("POST", "/api/phone", `{"do":"add"}`); n == 200 {
		t.Error("a phone let another phone in", s)
	}
	if n, s := ask("POST", "/api/phone", `{"do":"push","text":"{\"endpoint\":\"http://127.0.0.1/\"}"}`); n == 200 {
		t.Error(s)
	}
	for i := 0; i < 6; i++ { // guessing ends it
		if i == 0 {
			phoneAction(in{ctx: context.Background(), Do: "add"})
		}
		ask("POST", "/phone/in", `{"code":"AAAAAAAA"}`)
	}
	if phonePair.code != "" {
		t.Error("it can be guessed forever")
	}
	if _, err := phoneAction(in{ctx: context.Background(), Do: "drop", ID: S.Cfg.Phones[0].ID}); err != nil {
		t.Fatal(err)
	}
	no("removed", 401, "GET", "/api/state")
	for i := 0; i < 100; i++ {
		if said, _ := os.ReadFile(filepath.Join(dir, "said")); strings.Contains(string(said), "serve --https=4648 off") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the address stays up without a phone")
}
