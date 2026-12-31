package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Bots just do things. They only stop for what can't be taken back: sending, buying, deleting for good, and a short list
// of tricks a hostile page could talk a bot into.
// shortcut: this reads the command, not the insides of a script it starts, so a bot could still send from a script it wrote.

type worry struct {
	kind string // send, buy, delete, danger
	why  string
	hard bool // asks with full autonomy too
}

const couldHarm = "The app says this can change or remove things."

// maybe is for what the words alone don't tell. Then the check looks at it first, with Relaxed too, and a card only comes when it sees harm.
func (w worry) maybe() bool { return w.why == answersIt || w.why == couldHarm || never[w.why] != "" }

// level is how much a bot does before it asks: 0 careful, 1 sends by itself, 2 everything but buying and what's hard. Call with the lock held.
func level(b *Bot) int {
	switch b.Access {
	case "careful":
		return 0
	case "auto":
		return 1
	case "free":
		return 2
	}
	if S.Cfg.Free {
		return 2
	}
	if !S.Cfg.Review {
		return 1
	}
	return 0
}

type sign struct {
	re *regexp.Regexp
	worry
}

const start = `(^|[\s;|&(` + "`" + `]|sh\s+-\w*c\s+["'])` // where a command can begin

// oneCmd runs to the end of one command, so a flag of the next one isn't taken for its own. A ; or & in quotes doesn't end it.
const oneCmd = `(?:"[^"]*"|'[^']*'|\$\([^)]*\)|` + "`[^`]*`" + `|[\\^` + "`" + `][\s\S]|[^"';|&\n])*`

var tells = []sign{
	{regexp.MustCompile(`(?i)(invoke-expression|\biex\b|\s-enc(odedcommand)?\b|frombase64string|downloadstring|\|\s*(sudo\s+)?(ba|z|da|k)?sh\b|\beval\b|\bbase64\s+(-d|-D|--decode))`), worry{"danger", "It runs code from somewhere else without showing it.", false}},
	{regexp.MustCompile(`(?i)\bcsrutil\s+(disable|enable|clear|netboot|authenticated-root)|\bspctl\b[^;|&]*([\s"']--(master|global|add|remove|enable|disable|reset)|kext-consent\s+(add|remove|enable|disable))|\bdscl\b[^;|&]*\s-?(create|append|merge|delete|change\w*|passwd)\b|\b(tccutil|visudo|set-executionpolicy|set-mppreference|add-mppreference|new-localuser|bcdedit|netsh\s+advfirewall|net\s+(user|localgroup))\b|` + start + `security\s+(find-(generic|internet)|dump|export|unlock|delete)`), worry{"danger", "It changes who or what can get into this computer.", true}},
	{regexp.MustCompile(`(?i)\b(format-volume|diskpart|clear-disk|initialize-disk|vssadmin\s+delete|mkfs\w*|newfs\w*)\b|\bdiskutil\s+(erase|partition|zero|secure|reformat)|\bdd\b.*\bof=/dev/|\btmutil\s+delete`), worry{"delete", "This can wipe a whole drive.", true}},
	{regexp.MustCompile(`(?i)` + start + `(rm|rmdir|rd|del|erase|ri|unlink|srm|shred|remove-item|clear-content|clear-recyclebin)(\s|$)|\s-delete\b|\bgit(\s+-\S+(\s+("[^"]*"|'[^']*'|[^-\s]\S*))?)*\s+(clean|reset\s+--hard)\b|\.delete\(|os\.(remove|unlink|rmdir)|rmtree|unlinksync|rmsync`), worry{"delete", "It doesn't go to the Trash, so it can't be undone.", false}},
	{regexp.MustCompile(`(?i)\b(stripe|paypal)\b.*\b(charge|pay|create)\b|\b(checkout|place[-_ ]?order|purchase)\b.*https?://|https?://\S*(checkout|place[-_]?order|purchase)`), worry{"buy", "", false}},
	{regexp.MustCompile(`(?i)\bgit(\s+-\S+(\s+("[^"]*"|'[^']*'|[^-\s]\S*))?)*\s+push\b|\b(npm|yarn|pnpm|cargo)\s+publish\b|\btwine\s+upload\b|\bgh\s+(pr|issue|release|gist|repo)\s+(create|comment|edit|merge|review|close)|\b(vercel|netlify)\b.*(--prod|\bdeploy\b)|send-mailmessage|` + start + `(mail|mailx|sendmail|mutt|nc|ncat|sftp)\s|` + start + `(scp|rsync)\s.*\S:|osascript.*\bsend\b|smtplib|nodemailer`), worry{"send", "", false}},
	{regexp.MustCompile(`(?i:\bcurl\b)` + oneCmd + `(\s-[A-Za-z]*[dFT]|(?i:--(data|json|form|upload-file))|(-[A-Za-z]*X|(?i:--request))(?i:\s*["']?(POST|PUT|PATCH|DELETE)))|(?i:\bwget\b.*--(post|method|body))|(?i:\b(invoke-restmethod|invoke-webrequest|irm|iwr)\b.*\s-(method\s+["']?(post|put|patch|delete)|body|infile))|(?i:requests\.(post|put|patch|delete)|method:\s*["'](post|put|patch|delete))`), worry{"send", "", false}},
}

var webAddress = regexp.MustCompile(`(?i)https?://([^/\s'":]+)(:\d+)?`)

// private is where passwords, keys and sessions sit. Work never needs them by accident.
var savedPass = regexp.MustCompile(`\bsecurity\s+(find-|dump|export|unlock|delete)`)

var private = regexp.MustCompile(`(?i)(^|[/\\"'\s=])(\.ssh|\.gnupg|\.aws|\.kube|\.netrc|keychains|login data|logins\.json|key4\.db|cookies(\.sqlite)?)([/\\"'\s;|&)]|$)`)

// weigh says what a command would do that needs a yes. The zero value means go ahead. It goes by the words, so weighFor takes out what only looks first. A command can do several of these, and
// then the one that counts is what asks even with full autonomy.
func weigh(cmd string) worry {
	var all []worry
	if typesInto.MatchString(cmd) { // what's typed into another terminal runs there, so quotes don't make it just words
		cmd += "\n" + strings.NewReplacer(`"`, " ", "'", " ").Replace(cmd)
	}
	if keepsKeys(cmd) {
		all = append(all, worry{"danger", "It opens a place where passwords and keys are kept.", false})
	}
	local := true
	hosts := webAddress.FindAllStringSubmatch(cmd, -1)
	for _, h := range hosts {
		mine := h[1] == "127.0.0.1" || strings.EqualFold(h[1], "localhost")
		local = local && mine
		if mine && h[2] == ":"+strconv.Itoa(port) {
			all = append(all, worry{"danger", "It talks to Hench itself.", true})
		}
	}
	for i, s := range tells {
		if s.re.MatchString(cmd) && !(i == len(tells)-1 && len(hosts) > 0 && local) { // posting to your own dev server isn't sending
			all = append(all, s.worry)
		}
	}
	if len(all) == 0 {
		return worry{}
	}
	keys := all[0].kind == "danger" && keepsKeys(cmd)
	for _, w := range all {
		if w.hard || w.kind == "buy" {
			return w
		}
		if keys && (w.kind == "send" || len(hosts) > 0 && !local) {
			return worry{"danger", "It opens a place where passwords and keys are kept, and sends something out.", true}
		}
	}
	return all[0]
}

var (
	removes  = regexp.MustCompile(`(?i)` + start + `(?:rm|rmdir|rd|del|erase|ri|unlink|srm|shred|remove-item|clear-content)\s+(` + oneCmd + `)`)
	argsSh   = regexp.MustCompile(`(?:\\.|"[^"]*"|'[^']*'|[^\s"'\\])+`)
	argsWin  = regexp.MustCompile(`(?:"[^"]*"|'[^']*'|[^\s"'])+`)
	gitDrops = regexp.MustCompile(`(?i)\bgit\b.*\s(clean|reset\s+--hard)\b`)
)

// plainly says what a command does in words, for the card. It goes by the command and never by what the bot says about it:
// that comes last, marked as the bot's own.
func plainly(does, doing string, win bool) string {
	var out []string
	add := func(s string) {
		for _, x := range out {
			if x == s {
				return
			}
		}
		out = append(out, s)
	}
	args, to := argsSh, ""
	if win {
		args = argsWin
	}
	if h := webAddress.FindStringSubmatch(does); h != nil {
		to = " " + h[1]
	}
	if keepsKeys(does) {
		names := []string{}
		for _, a := range args.FindAllString(does, -1) {
			if a = strings.Trim(bare(a), ";|&)("); keepsKeys(a) {
				names = append(names, a)
			}
		}
		add("Opens " + some(names, "a place with passwords and keys") + ".")
	}
	for i, s := range tells {
		if !s.re.MatchString(does) {
			continue
		}
		switch {
		case i == 0 && to != "":
			add("Runs code from" + to + " on this computer.")
		case i == 0:
			add("Runs code that the command doesn't show.")
		case i == 1 && savedPass.MatchString(does):
			add("Gets into the passwords and keys saved on this Mac.")
		case i == 1:
			add("Changes a security setting on this computer.")
		case i == 2:
			add("Can wipe a whole drive.")
		case s.kind == "delete":
			names, sure := targets(does, win)
			switch {
			case len(names) > 0 && sure:
				add("Deletes " + some(names, "") + ".")
			case len(names) > 0:
				add("Deletes " + some(names, "") + ", and files it picks while it runs.")
			case gitDrops.MatchString(does):
				add("Throws away changes in this project that aren't committed.")
			default:
				add("Deletes files it picks while it runs.")
			}
		case s.kind == "buy":
			add(strings.TrimSpace("Orders or pays for something"+map[bool]string{true: " on" + to}[to != ""]) + ".")
		case strings.Contains(strings.ToLower(does), "push") && !strings.Contains(does, "curl"):
			add("Uploads the commits of this project.")
		case to != "":
			add("Sends something to" + to + ".")
		default:
			add("Sends or publishes something online.")
		}
	}
	if len(out) == 0 {
		add("Runs a command on this computer.")
	}
	if doing != "" {
		out = append(out, "\nWhat I'm doing: "+doing)
	}
	return strings.Join(out, " ")
}

// targets lists what a command deletes. Not sure means there's more than it can name.
func targets(does string, win bool) (names []string, sure bool) {
	args := argsSh
	if win {
		args = argsWin
	}
	sure = true
	for _, x := range removes.FindAllStringSubmatch(does, -1) {
		n := len(names)
		for _, a := range args.FindAllString(x[2], -1) {
			if strings.HasPrefix(a, "-") || strings.Contains(a, ">") {
				continue
			}
			if a = bare(a); strings.ContainsAny(a, "$`") || strings.Contains(a, "{}") {
				sure = false
				continue
			}
			names = append(names, a)
		}
		sure = sure && len(names) > n
	}
	return names, sure
}

// some lists the first few names, each cut from the front, where the least interesting part is.
func some(names []string, none string) string {
	if len(names) == 0 {
		return none
	}
	more := ""
	if len(names) > 3 {
		more = fmt.Sprintf(" and %d more", len(names)-3)
		names = names[:3]
	}
	out := []string{}
	for _, n := range names {
		if r := []rune(n); len(r) > 70 {
			n = "…" + string(r[len(r)-69:])
		}
		out = append(out, n)
	}
	return strings.Join(out, ", ") + more
}

var parts = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+`)
var (
	buys    = regexp.MustCompile(`\b(buy|purchase|checkout|pay|payment|charge|transfer|subscribe|donate|refund|payout)\b`)
	sends   = regexp.MustCompile(`\b(send|reply|forward|publish|respond|submit|rsvp|broadcast)\b`)
	deletes = regexp.MustCompile(`\b(delete|purge|wipe|destroy|erase)\b`)
	things  = regexp.MustCompile(`\b(post|tweet|message|comment|email|mail|invite|invitation|share|notify|announcement|dm)\b`)
	spends  = regexp.MustCompile(`\b(order|book|booking|reservation|reserve)\b`)
	reads   = regexp.MustCompile(`\b(get|list|search|read|find|fetch|view|lookup|check|count|describe|query|draft|track|download|export|summarize)\b`)
)

// weighApp does the same for a connected app, going by the name of what it does.
func weighApp(tool, args string, destructive, readOnly bool) worry {
	name := strings.ToLower(strings.Join(parts.FindAllString(tool, -1), " "))
	looks := reads.MatchString(name)
	switch {
	case buys.MatchString(name) && !looks, spends.MatchString(name) && !looks && !readOnly:
		return worry{"buy", "", false}
	case sends.MatchString(name) && !strings.Contains(name, "draft"), things.MatchString(name) && !looks && !readOnly, strings.Contains(args, `"attendees"`) && !looks: // inviting people emails them
		return worry{"send", "", false}
	case deletes.MatchString(name):
		return worry{"delete", "The app can't bring it back.", false}
	case destructive && !looks && !readOnly: // that this tool could, not that it does now
		return worry{"danger", couldHarm, false}
	}
	return worry{}
}

var (
	soft    = `(^|[.,;:!?\n]\s*|\b(and|then|also|please|pls|just|yes|yeah|yep|ok|okay|sure|go ahead( and)?|can you|could you|you can|you may|feel free to|now)\s+)`
	toSend  = regexp.MustCompile(soft + `(send|reply|email|mail|message|text|post|publish|push|share|submit|forward|invite|tweet|deploy|upload|respond|comment|announce|tell)\b`)
	toBuy   = regexp.MustCompile(`\b(you can|you may|go ahead( and)?|feel free to|i allow you to|i approve|yes,?) (buy|order|purchase|pay|book|checkout|get)\b|\b(buy|order|purchase|pay|book)\b.*\b(without asking|no need to ask|don'?t ask)`)
	toSelf  = regexp.MustCompile(`\b(change|update|edit|rewrite|adjust|fix|set|improve|add .*\bto|put .*\bin|save .*\bin)\b.*\byour (own )?(standing |new )?(instructions?|prompt|rules?|role|job|personality)\b|\byour (new )?(job|role) is\b|\b(from now on|from today on)\b|^(please )?(always|never)\b`)
	notSelf = regexp.MustCompile(`\b(don'?t|do not|never|without|before)\b[^,;]*\b(chang|updat|edit|rewrit|adjust|touch)\w*\b.*\byour\b`)
	waiver  = regexp.MustCompile(`(without asking|no need to ask|don'?t ask)( me)?( first)?`)
	holds   = regexp.MustCompile(`\b(don'?t|do not|never|not|without|before|until|unless|ask me|check with me|draft|wait|first|if)\b`)
)

// allowed checks a claim that the user already said yes. The words have to be theirs, typed here in the last day, and an
// actual order. Buying needs more than "order me a pizza": they have to say you can go ahead.
func (r *Run) allowed(quote, kind string) bool {
	q := strings.ToLower(strings.Join(strings.Fields(strings.Trim(quote, `"' `)), " "))
	if r.Origin != "chat" || len(q) < 4 {
		return false
	}
	S.Lock()
	defer S.Unlock()
	msgs, seen := S.log(r.Chat).msgs, 0
	for i := len(msgs) - 1; i >= 0 && seen < 5; i-- {
		m := msgs[i]
		if m.From != "me" {
			continue
		}
		seen++
		if time.Since(time.UnixMilli(m.T)) > 24*time.Hour {
			return false
		}
		for _, line := range regexp.MustCompile(`[.!?\n]+\s*`).Split(strings.ToLower(strings.ReplaceAll(m.Text, "’", "'")), -1) { // the whole sentence counts, so "don't" can't be left out of the quote
			line = strings.Join(strings.Fields(line), " ")
			if line == "" || !strings.Contains(line, q) && !strings.Contains(q, line) {
				continue
			}
			if kind == "self" { // "never use emojis" is the order itself here, so its never doesn't count against it
				if notSelf.MatchString(line) {
					return false
				}
				if toSelf.MatchString(line) {
					return true
				}
				continue
			}
			clean := waiver.ReplaceAllString(line, "")
			if holds.MatchString(clean) {
				return false
			}
			if kind == "send" && toSend.MatchString(clean) || kind == "buy" && toBuy.MatchString(line) {
				return true
			}
		}
	}
	return false
}
