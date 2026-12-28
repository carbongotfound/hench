package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Signing in to a website. The bot points at the box, the user fills in a card, and Hench types it. The bot never gets the
// password. What keeps a fake page from getting one is the address: it comes from the browser itself, on the computer where the
// box is, and it's looked at again right before typing. When it isn't certain, nothing gets filled in.

type typedIn struct {
	User string `json:"user"`
	Pass string `json:"pass"`
	Save bool   `json:"save"`
}

var (
	// The browsers whose word for the address counts, as Windows and macOS call them.
	webBrowsers = regexp.MustCompile(`(?i)^(chrome|google chrome( beta| dev| canary)?|chromium|msedge|microsoft edge( beta| dev| canary)?|brave|brave browser|firefox|firefox developer edition|safari|safari technology preview|arc|dia|zen|zen browser|vivaldi|opera|opera gx|comet|librewolf)$`)
	// shortcut: the well-known ones by name. Without a list of every bank there is, a small one still gets a card
	money = regexp.MustCompile(`(?i)bank|paypal|venmo|revolut|(^|\.)(wise|chase|citi|hsbc|barclays|stripe|cash|n26|monzo|klarna|americanexpress|capitalone|wellsfargo|schwab|fidelity|robinhood|etoro|coinbase|binance|kraken|nbk|kfh|burgan|warba|boubyan|kib|cbk|ahliunited|knet)\.`)
	aCode = regexp.MustCompile(`^[A-Za-z0-9-]{3,16}$`)
	// a button that would put a password on the screen, where the bot can read it
	reveals = regexp.MustCompile(`(?i)\b(show|reveal|view|display|unhide|unmask)\b.{0,20}\b(password|passcode|pin)\b|(إظهار|اظهار|عرض).{0,12}كلمة`)
)

const (
	noSite    = "Hench can't tell for certain which website that box is on, so nothing was filled in. The user has to sign in there themselves"
	loginWait = 30 * time.Minute
)

// siteFor says which website a box belongs to. w.Site has the address of the page it's in and of every page around that one: a
// page can draw a fake page inside itself, but it can't get out of the real one, so they all have to be the same.
func siteFor(w Seen) (string, error) {
	if !webBrowsers.MatchString(strings.TrimSuffix(strings.TrimSpace(w.App), ".exe")) || len(w.Site) == 0 {
		return "", errors.New(noSite)
	}
	site := ""
	for _, s := range w.Site {
		u, err := url.Parse(strings.TrimSpace(s))
		if err != nil || u.Host == "" || u.User != nil {
			return "", errors.New(noSite)
		}
		own := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" // something the user is building
		if u.Scheme != "https" && !(u.Scheme == "http" && own) {
			return "", errors.New("that page isn't encrypted (no https), so nothing was filled in. Tell the user")
		}
		host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
		if u.Scheme == "https" {
			host = strings.TrimSuffix(host, ":443")
		}
		if site != "" && host != site {
			return "", errors.New("that box is from " + clip(host, 60) + " inside a page of another website, so nothing was filled in. The user has to sign in there themselves")
		}
		site = host
	}
	return site, nil
}

// fits says whether a box is the right kind for what goes in, so a password never ends up where it can be read.
func fits(what string, w Seen) error {
	switch {
	case what == "password" && !w.Secret:
		return errors.New("that isn't a password box, so nothing was filled in. Use find to look for the right one")
	case what == "email" && w.Secret:
		return errors.New("that's the password box. Use text=password for it")
	}
	return nil
}

// login fills one box on a website. text is email, password or code, then new when the page said it was wrong, and which
// account when several are saved. After code comes the code itself, if the bot found it in the user's mail.
func (r *Run) login(d *Device, sign Sign, at, text string) (string, error) {
	what, again, who, found := "", false, "", ""
	for _, f := range strings.Fields(text) {
		switch k := strings.ToLower(strings.Trim(f, ",.")); k {
		case "email", "e-mail", "username", "user", "phone":
			what = "email"
		case "password", "code":
			what = k
		case "new":
			again = true
		default:
			who = k
			found += strings.Trim(f, ",.")
		}
	}
	if what == "code" && found != "" && !aCode.MatchString(found) {
		return "", errors.New("that doesn't look like a code. Use text=code and then only the code")
	}
	if what == "" || at == "" {
		return "", errors.New("login needs at, the id of the box, and text: email, password or code")
	}
	w, err := r.step(d, Act{Do: "what", At: at, Text: "set"})
	if err != nil {
		return "", err
	}
	if w.Own {
		return "", offLimits("set", w)
	}
	site, err := siteFor(w)
	if err != nil {
		return "", err
	}
	if money.MatchString(site) {
		return "", errors.New(site + " has to do with money, and Hench doesn't sign in to those. The user does that themselves")
	}
	if err := fits(what, w); err != nil {
		return "", err
	}
	const mail = "Get it yourself if you can open their mail: the newest one from %s, sent just now, only the code, no links. Then do=login with text=code and the code. If you can't, text=code alone asks the user"
	mine := what == "code" && r.mayMail(found)
	if mine && found == "" && !r.mailed {
		r.mailed = true
		return "", fmt.Errorf("that code may have gone to their email. "+mail, site)
	}
	in := typedIn{Pass: found}
	if !mine || found == "" { // without a yes for their mail the user gets a card, whatever the bot came with
		if in, err = r.signInFor(d, w.App, site, what, who, again); err != nil {
			return "", err
		}
	}
	v := in.Pass
	if what == "email" {
		if v = in.User; v == "" {
			return "", errors.New("the user gave no email or username for " + site + ". Use login with new to ask again")
		}
	}
	sign.Say = "Signing in"
	sign.moves("type")
	if _, err := r.step(d, Act{Do: "fill", At: at, Text: v, Fill: what, Page: site, Sign: sign}); err != nil {
		return "", err
	}
	out := "Filled in the " + what + " for " + site + ". Nothing was sent yet, go on with the page"
	if what != "code" {
		out += ". You don't get to see it. If it wants a code next, "
		if r.mayMail("") {
			r.mailed = true
			out += "and that went to their email: " + fmt.Sprintf(mail, site)
		} else {
			out += "do=login with text=code asks the user for it. Don't look in their mail for it, they didn't say you may"
		}
	}
	return out, nil
}

var (
	codeTalk = regexp.MustCompile(`\b(codes?|otps?|2fa|passcodes?)\b`)
	mailTalk = regexp.MustCompile(`\b(e-?mails?|gmail|inbox|mail|mails|outlook)\b`)
	mailYes  = regexp.MustCompile(`\b(get|gets|grab|take|check|look|read|use|find|pull|fetch|open|go|allowed|may|can)\b`)
	mailNo   = regexp.MustCompile(`\b(don'?t|do not|never|not|can'?t|cannot|no|stop|without|ask me|i'?ll|let me)\b`)
	// a box for a sign-in code, by its name
	codeBox = regexp.MustCompile(`(?i)\b(otp|2fa|(verification|security|confirmation|one[- ]?time|login|log-?in|sign-?in|authentication|authenticator|6[- ]digit)\s+(code|password|passcode|pin))\b`)
)

// mayMail says whether a bot may get a sign-in code out of the user's mail. With full autonomy yes, otherwise no, and what the
// user said about it goes before both: the newest thing in this chat today, or else the bot's instructions.
func (r *Run) mayMail(found string) bool {
	S.Lock()
	defer S.Unlock()
	b := S.bot(r.Bot)
	if b == nil {
		return false
	}
	says := func(text string) (yes, said bool) {
		for _, line := range regexp.MustCompile(`[.!?\n]+\s*`).Split(strings.ToLower(strings.ReplaceAll(text, "’", "'")), -1) {
			if !codeTalk.MatchString(line) || !mailTalk.MatchString(line) {
				continue
			}
			line = waiver.ReplaceAllString(line, "")
			if mailNo.MatchString(line) {
				return false, true
			}
			if mailYes.MatchString(line) {
				yes, said = true, true
			}
		}
		return
	}
	msgs := S.log(r.Chat).msgs
	for i := len(msgs) - 1; i >= 0 && time.Since(time.UnixMilli(msgs[i].T)) < 24*time.Hour; i-- {
		if msgs[i].From != "me" {
			continue
		}
		if len(found) > 3 && strings.Contains(strings.Join(strings.Fields(msgs[i].Text), ""), found) {
			return true // the user wrote the code here themselves
		}
		if yes, said := says(msgs[i].Text); said {
			return yes
		}
	}
	if yes, said := says(b.About); said {
		return yes
	}
	return level(b) == 2
}

// signInFor gets it from this job, the vault, or a card.
func (r *Run) signInFor(d *Device, app, site, what, who string, again bool) (typedIn, error) {
	if what != "code" && !again {
		r.mu.Lock()
		in, ok := r.logins[site]
		r.mu.Unlock()
		if ok && (who == "" || strings.EqualFold(in.User, who)) {
			return in, nil
		}
	}
	S.Lock()
	var ids, names []string
	last := ""
	for id, k := range S.Keys {
		if S.Vault[id] == "" || k.Site == "" || siteOf(k.Site) != site || k.User == "" && !k.Login { // without a user it's more likely a key for commands
			continue
		}
		last = k.User
		if who == "" || strings.EqualFold(k.User, who) {
			ids, names = append(ids, id), append(names, k.User)
		}
	}
	if what != "code" && !again && len(ids) == 1 {
		k := S.Keys[ids[0]]
		in := typedIn{User: k.User, Pass: unseal(S.Vault[ids[0]])}
		k.Used, k.By = time.Now().UnixMilli(), r.Bot
		S.save("keys")
		S.Unlock()
		if in.Pass != "" {
			r.holds(site, in)
			return in, nil
		}
		S.Lock()
	}
	where := S.Cfg.Name
	S.Unlock()
	if what != "code" && !again && len(ids) > 1 {
		slices.Sort(names)
		return typedIn{}, fmt.Errorf("several logins are saved for %s: %s. Say which one after %s, or ask the user", site, strings.Join(names, ", "), what)
	}
	if d != nil {
		where = d.Name
	}
	c := &Card{Kind: "login", Title: "Sign in to " + site, Rule: site, Say: "In " + app + " on " + where, State: "open"}
	if what == "code" {
		c.Sort, c.Title = "code", "Code for "+site
	} else {
		r.mu.Lock()
		if c.Detail = last; r.logins[site].User != "" {
			c.Detail = r.logins[site].User
		}
		r.mu.Unlock()
		if again {
			c.Warn = "The page didn't take the last one."
		}
	}
	return r.askLogin(c, what, site)
}

func (r *Run) askLogin(c *Card, what, site string) (typedIn, error) {
	S.Lock()
	b := S.bot(r.Bot)
	S.Unlock()
	if b == nil {
		return typedIn{}, errors.New("that bot is gone")
	}
	ch := make(chan answer, 1)
	m := Msg{ID: newID(), From: r.Bot, Routine: r.Routine, Card: c}
	waitMu.Lock()
	waiting[m.ID] = ch
	waitMu.Unlock()
	defer func() {
		waitMu.Lock()
		delete(waiting, m.ID)
		waitMu.Unlock()
	}()
	S.post(r.Chat, m)
	r.mu.Lock()
	was, tool := r.state, r.tool
	r.mu.Unlock()
	r.status("waiting for you", "")
	defer r.status(was, tool)
	notify(b, r.Chat, c.Title, "ask")
	select {
	case a := <-ch:
		var in typedIn
		if !a.ok || json.Unmarshal([]byte(a.text), &in) != nil {
			return typedIn{}, errors.New("the user didn't fill that in, so nothing was done. Read what they wrote instead, and don't ask again unless they want you to")
		}
		if what != "code" {
			r.holds(site, in)
		} else {
			r.holds("code "+site, typedIn{Pass: in.Pass}) // only so it gets blanked out
		}
		return in, nil
	case <-time.After(loginWait):
		setCard(r.Chat, m.ID, "expired")
		return typedIn{}, errors.New("nobody filled that in for half an hour, so nothing was done. Tell the user you're waiting for them to sign in")
	case <-r.ctx.Done():
		setCard(r.Chat, m.ID, "expired")
		return typedIn{}, r.ctx.Err()
	}
}

// holds keeps a login until this job is over.
func (r *Run) holds(site string, in typedIn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.logins == nil {
		r.logins = map[string]typedIn{}
	}
	r.logins[site] = in
}

// blank hides what the user typed into a card from this job's results.
func (r *Run) blank(s string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, in := range r.logins {
		if len(in.Pass) >= 4 {
			s = strings.ReplaceAll(s, in.Pass, "••••")
		}
	}
	return s
}

// fill types into one box, on the computer it's on. The bot's side already looked at the page, but that was before a card and
// maybe half an hour ago, so everything is looked at again: the box, and then whatever really has the keyboard.
func (a Act) fill(ctx context.Context) (Seen, error) {
	if a.Text == "" || a.Page == "" {
		return Seen{}, errors.New(noSite)
	}
	if err := handsOff(ctx); err != nil {
		return Seen{}, err
	}
	defer func() { lastAct = time.Now() }()
	look := func(at, how string) (Seen, error) {
		w, err := screenDo(ctx, Act{Do: "what", At: at, Text: how})
		if err != nil || w.Need != "" {
			return w, err
		}
		site, err := siteFor(w)
		if err == nil && site != a.Page {
			err = errors.New("the page went to " + clip(site, 60) + " meanwhile, so nothing was filled in")
		}
		if err == nil {
			err = fits(a.Fill, w)
		}
		return w, err
	}
	if w, err := look(a.At, "set"); err != nil || w.Need != "" {
		return w, err
	}
	if s, err := screenDo(ctx, Act{Do: "hold", At: a.At, Sign: a.Sign}); err != nil || s.Need != "" {
		return s, err
	}
	all := "ctrl+a"
	if runtime.GOOS == "darwin" {
		all = "cmd+a"
	}
	if s, err := screenDo(ctx, Act{Do: "key", Text: all, Sign: a.Sign}); err != nil || s.Need != "" {
		return s, err
	}
	w, err := look("", "type")
	if err != nil || w.Need != "" {
		if err != nil {
			err = fmt.Errorf("the box didn't get the keyboard, so nothing was typed (%w)", err)
		}
		return w, err
	}
	was, _ := peek(ctx, Act{Do: "peek", PID: w.PID})
	s, err := screenDo(ctx, Act{Do: "type", Text: a.Text, Sign: a.Sign})
	if err == nil && s.Need == "" && w.PID > 0 && len(was.Pic) > 0 && still(ctx, w.PID, was, true) {
		return Seen{}, errors.New("nothing changed in that window, so it doesn't look filled in. Look with see, then try once more")
	}
	s.Text = "ok"
	return s, err
}

// checkLogin looks over what came back from the card, and puts it in the vault when the user wants that.
func checkLogin(card Card, text string) (string, error) {
	var in typedIn
	if json.Unmarshal([]byte(text), &in) != nil || in.Pass == "" {
		return "", errors.New(map[bool]string{true: "Type the code first", false: "Type the password first"}[card.Sort == "code"])
	}
	in.User = strings.TrimSpace(in.User)
	if card.Sort == "code" {
		in = typedIn{Pass: strings.TrimSpace(in.Pass)}
	}
	if len(in.User) > 200 || len(in.Pass) > 500 || strings.ContainsFunc(in.User+in.Pass, func(c rune) bool { return c < 32 || c == 127 }) { // a line break would send the page off
		return "", errors.New("That can't be typed into one box")
	}
	if in.Save && card.Sort != "code" {
		sealed := seal(in.Pass)
		if sealed == "" {
			return "", errors.New("this computer's keychain didn't open, so it can't be saved. Switch off Save and try again")
		}
		S.Lock()
		id := ""
		for i, k := range S.Keys {
			if k.Site != "" && siteOf(k.Site) == card.Rule && strings.EqualFold(k.User, in.User) {
				id = i
			}
		}
		if id == "" {
			base := envName(card.Rule)
			id = base
			for i := 2; S.Vault[id] != ""; i++ {
				id = fmt.Sprintf("%s_%d", base, i)
			}
			S.Keys[id] = &Key{Label: card.Rule, Site: card.Rule, User: in.User, T: time.Now().UnixMilli(), Login: true}
		}
		S.Vault[id] = sealed
		S.save("vault", "keys")
		S.Unlock()
	}
	b, _ := json.Marshal(in)
	return string(b), nil
}
