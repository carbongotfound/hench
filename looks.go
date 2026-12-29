package main

import (
	"encoding/json"
	"regexp"
	"runtime"
	"strings"
)

// Most of what a bot runs only looks: names, sizes, a search, a log. That never asks, however scary the words in it are
// ("grep 'rm -rf'"). So a command is read the way the shell reads it and split up, every part that is known to only look
// is taken out, and weigh judges what's left. Whatever this doesn't understand stays in, so it can take a question away
// but never add a way around one. The one thing to look out for is what's inside files with keys: names are fine, contents ask.

// weighFor is weigh for a command as it will run, on this computer or on d. The second value is the part that does more than look.
func weighFor(d *Device, cmd string) (worry, string) {
	return weighIn(cmd, onWindows(d))
}

func onWindows(d *Device) bool {
	if d != nil {
		return d.OS == "windows"
	}
	return runtime.GOOS == "windows"
}

func weighIn(cmd string, win bool) (worry, string) {
	left := cmd
	if len(cmd) < 10000 {
		if win {
			left = psRest(cmd)
		} else {
			left = shRest(cmd)
		}
	}
	if left == "" {
		return worry{}, ""
	}
	return weigh(left), left
}

var (
	ownFiles = regexp.MustCompile(`((appdata\S*|application support)[/\\]+hench)[/\\]+files\b`)
	ownRules = regexp.MustCompile(`\b(config|bots)\.json\b`) // what bots may do is in these
	ownPlace = regexp.MustCompile(`(appdata\S*|application support)[/\\]+hench`)
	openKey  = regexp.MustCompile(`(?i)\.ssh[/\\][^/\\]+\.pub$`) // the half of a key that's for giving away
)

// ownData says whether a command or a path is about what Hench keeps for itself. The bots' own files are in there too, those are theirs.
func ownData(s string) bool {
	S.Lock()
	dir := strings.ToLower(S.dir)
	S.Unlock()
	s = strings.ToLower(bare(s))
	if !strings.Contains(s, "..") {
		s = ownFiles.ReplaceAllString(strings.NewReplacer(dir+"/files", "", dir+`\files`, "").Replace(s), "")
	}
	return strings.Contains(s, dir) || ownPlace.MatchString(s)
}

// ownLock says whether a command could change what bots are allowed to do. Everything else in there is theirs to use, without a question.
func ownLock(does string) bool { return ownData(does) && ownRules.MatchString(strings.ToLower(does)) }

// bare takes the quotes out, and the \ in front of a space, so a path reads the same however it was written.
func bare(s string) string { return strings.NewReplacer(`\ `, " ", `"`, "", "'", "").Replace(s) }

func keepsKeys(s string) bool {
	return (private.MatchString(s) || private.MatchString(bare(s))) && !openKey.MatchString(s)
}

// ---- sh, bash and zsh ----

type shWord struct {
	s     string // without its quotes
	moves bool   // a variable, a * or a command decides what it really is
}

type shReader struct {
	s      string
	i      int
	opens  []shWord // files whose contents come out
	cds    []shWord
	groups bool // loops, if and ( ), where the parts belong together
}

// stretch is one command, or several joined by a |.
type stretch struct {
	from, to   int
	looks, set bool // set: it puts something in place for the commands after it
}

func shRest(cmd string) string {
	p := &shReader{s: cmd}
	all, ok := p.list(0)
	if !ok {
		return cmd
	}
	if keepsKeys(cmd) {
		away := false // into a folder with keys
		for _, w := range p.cds {
			away = away || w.moves || keepsKeys(w.s)
		}
		for _, w := range p.opens {
			if w.moves || keepsKeys(w.s) || away && !strings.HasPrefix(w.s, "/") && !strings.HasPrefix(w.s, "~") && !strings.HasPrefix(w.s, "$HOME") {
				return cmd
			}
		}
	}
	left, done := "", true
	for _, x := range all {
		done = done && x.looks
		if !x.looks || x.set {
			left += cmd[x.from:x.to]
		}
	}
	if done {
		return ""
	}
	if p.groups {
		return cmd
	}
	return left
}

var (
	varName  = regexp.MustCompile(`^(\w+|[?$!#@*-]|\{#?\w+((%%?|##?|:-?)[\w./*-]*)?\})`)
	assigns  = regexp.MustCompile(`^([A-Za-z_]\w*)=`)
	steers   = regexp.MustCompile(`^(PATH|IFS|ENV|HOME|CDPATH|SHELLOPTS|BASH\w*|ZDOTDIR|FPATH|fpath|path|cdpath|PS4|NULLCMD|READNULLCMD|EDITOR|VISUAL|BROWSER|\w*PAGER|LESS\w*|GIT_\w+|GH_\w+|LD_\w+|DYLD_\w+|RIPGREP\w*|GREP\w*|AWK\w*)$`)
	toNull   = regexp.MustCompile(`^>>?(\s*/dev/null($|[\s;|&)])|&\s*[12]($|[\s;|&)]))`)
	binDirs  = regexp.MustCompile(`^(/usr/local/bin|/opt/homebrew/bin|/usr/bin|/bin|/usr/sbin|/sbin)/([\w.\[-]+)$`)
	plainArg = regexp.MustCompile(`^[\w.-]+$`)
)

// list reads commands up to end, 0 for all of it. Not ok means this isn't something it can read for sure.
func (p *shReader) list(end byte) (out []stretch, ok bool) {
	cur := stretch{from: p.i, looks: true}
	var words []shWord
	var w shWord
	in, quoted, bad, fed, input := false, false, false, false, false // in a word
	start := p.i
	endWord := func() {
		if in {
			if input {
				p.opens, input = append(p.opens, w), false
			} else {
				if !quoted && w.s == "=" || strings.HasPrefix(p.s[start:], "=") && len(w.s) > 1 { // zsh looks up a program for =word
					bad = true
				}
				if quoted && len(words) == 0 && (keywords[w.s] || assigns.MatchString(w.s) && !assigns.MatchString(p.s[start:])) {
					bad = true
				}
				words = append(words, w)
			}
		}
		w, in, quoted = shWord{}, false, false
	}
	endCmd := func(pipe bool) {
		endWord()
		looks, set := true, false
		if len(words) > 0 {
			looks, set = p.looks(words, fed)
		}
		cur.looks, cur.set = cur.looks && looks && !bad && !input, cur.set || set
		words, bad, input, fed = nil, false, false, pipe
	}
	endStretch := func() {
		endCmd(false)
		cur.to = p.i
		if strings.TrimSpace(p.s[cur.from:cur.to]) != "" {
			out = append(out, cur)
		}
		cur = stretch{from: p.i, looks: true}
	}
	inner := func() bool { // $( ), <( ) and ( ): what runs in there counts for the command around it
		all, ok := p.list(')')
		for _, x := range all {
			bad = bad || !x.looks
		}
		return ok
	}
	dollar := func() bool {
		if strings.HasPrefix(p.s[p.i:], "$((") {
			return false
		}
		if strings.HasPrefix(p.s[p.i:], "$(") {
			p.i += 2
			w.moves = true
			w.s += "$("
			return inner()
		}
		m := varName.FindString(p.s[p.i+1:])
		if m == "" {
			if p.i+1 < len(p.s) && strings.IndexByte("'\"{[", p.s[p.i+1]) >= 0 {
				return false
			}
			w.s += "$"
			p.i++
			return true
		}
		w.moves = w.moves || m != "HOME" && m != "{HOME}"
		w.s += "$" + strings.Trim(m, "{}")
		p.i += 1 + len(m)
		return true
	}
	for p.i < len(p.s) {
		c := p.s[p.i]
		if !in && strings.IndexByte(" \t\r\n;&|()<>", c) < 0 {
			start = p.i
		}
		switch c {
		case ' ', '\t', '\r':
			endWord()
			p.i++
		case '\\':
			if p.i++; p.i >= len(p.s) {
				return nil, false
			}
			if p.s[p.i] != '\n' {
				in, quoted, w.s = true, true, w.s+string(p.s[p.i])
			}
			p.i++
		case '\'':
			n := strings.IndexByte(p.s[p.i+1:], '\'')
			if n < 0 {
				return nil, false
			}
			in, quoted, w.s = true, true, w.s+p.s[p.i+1:p.i+1+n]
			p.i += n + 2
		case '"':
			in, quoted = true, true
			for p.i++; ; {
				if p.i >= len(p.s) || p.s[p.i] == '`' {
					return nil, false
				}
				q := p.s[p.i]
				if q == '"' {
					p.i++
					break
				}
				if q == '$' {
					if p.i+1 < len(p.s) && p.s[p.i+1] == '"' {
						w.s += "$"
						p.i++
					} else if !dollar() {
						return nil, false
					}
					continue
				}
				if q == '\\' && p.i+1 < len(p.s) && strings.IndexByte("$`\"\\\n", p.s[p.i+1]) >= 0 {
					p.i++
					q = p.s[p.i]
				}
				w.s += string(q)
				p.i++
			}
		case '$':
			in = true
			if !dollar() {
				return nil, false
			}
		case '`':
			return nil, false
		case '#':
			if in {
				w.s += "#"
				p.i++
				break
			}
			for p.i < len(p.s) && p.s[p.i] != '\n' {
				p.i++
			}
		case '\n':
			if p.i++; fed && !in && len(words) == 0 { // goes on after a |
				break
			}
			endStretch()
		case ';':
			if p.i++; p.i < len(p.s) && p.s[p.i] == ';' {
				return nil, false
			}
			endStretch()
		case '&':
			if strings.HasPrefix(p.s[p.i:], "&>") { // &> /dev/null
				endWord()
				p.i++
				if !toNull.MatchString(p.s[p.i:]) || strings.HasPrefix(p.s[p.i:], ">&") {
					return nil, false
				}
				break
			}
			if p.i++; p.i < len(p.s) && p.s[p.i] == '&' {
				p.i++
			}
			endStretch()
		case '|':
			if p.i++; p.i < len(p.s) && p.s[p.i] == '|' {
				p.i++
				endStretch()
				break
			}
			if p.i < len(p.s) && p.s[p.i] == '&' {
				p.i++
			}
			endCmd(true)
		case '<':
			endWord()
			if p.i++; strings.HasPrefix(p.s[p.i:], "(") {
				p.i++
				w, in = shWord{"<(", true}, true
				if !inner() {
					return nil, false
				}
				break
			}
			if p.i < len(p.s) && strings.IndexByte("<&>", p.s[p.i]) >= 0 {
				return nil, false
			}
			input = true
		case '>':
			if in && !quoted && (w.s == "1" || w.s == "2") {
				w, in = shWord{}, false
			}
			endWord()
			m := toNull.FindString(p.s[p.i:])
			if m == "" {
				bad = true // it writes a file
				p.i++
				for p.i < len(p.s) && strings.IndexByte(">|& ", p.s[p.i]) >= 0 {
					p.i++
				}
				break
			}
			p.i += len(strings.TrimRight(m, " \t\r\n;|&)"))
		case '(':
			if in || len(words) > 0 {
				return nil, false
			}
			p.i++
			p.groups = true
			if !inner() {
				return nil, false
			}
			words = append(words, shWord{s: ")"})
		case ')':
			if end != ')' {
				return nil, false
			}
			endStretch()
			p.i++
			return out, true
		default:
			if strings.IndexByte("*?[", c) >= 0 && (c != '[' || in || !strings.HasPrefix(p.s[p.i+1:], " ") && !strings.HasPrefix(p.s[p.i+1:], "[ ")) {
				w.moves = true
			}
			in, w.s = true, w.s+string(c)
			p.i++
		}
	}
	endStretch()
	return out, end == 0
}

var (
	keywords = map[string]bool{"if": true, "then": true, "elif": true, "else": true, "while": true, "until": true, "do": true, "done": true, "fi": true, "{": true, "}": true, "!": true, "time": true, "for": true}
)

// looks says whether a command only looks, and whether it sets something up for the ones after it.
func (p *shReader) looks(ws []shWord, fed bool) (looks, set bool) {
	for len(ws) > 0 && keywords[ws[0].s] || len(ws) > 0 && ws[0].s == ")" {
		if ws[0].s == "for" {
			p.groups = true
			return len(ws) > 2 && plainArg.MatchString(ws[1].s) && !steers.MatchString(ws[1].s) && ws[2].s == "in", true
		}
		p.groups = p.groups || ws[0].s != "!" && ws[0].s != "time"
		ws = ws[1:]
	}
	for len(ws) > 0 {
		m := assigns.FindStringSubmatch(ws[0].s)
		if m == nil {
			break
		}
		if steers.MatchString(m[1]) {
			return false, true
		}
		if ws, set = ws[1:], true; len(ws) == 0 {
			return true, true
		}
	}
	if len(ws) == 0 {
		return true, set
	}
	if ws[0].moves {
		return false, set
	}
	name, args := ws[0].s, ws[1:]
	switch name {
	case "cd":
		if len(args) > 1 {
			return false, true
		}
		p.cds = append(p.cds, append(args, shWord{s: "~"})[0])
		return true, true
	case "read":
		for _, a := range args {
			if steers.MatchString(a.s) {
				return false, true
			}
		}
		return true, true
	}
	return p.only(name, args, fed), set
}

// looker is a program that only looks.
type looker struct {
	not   string // flags that would make it do more
	value string // short flags with a value after them
	free  int    // words before the files, like what grep searches for
	most  int    // words it may have, 0 for any number. uniq writes to its second one
	reads bool   // it shows what's in its files, not just that they're there
	no    *regexp.Regexp
}

var lookers = map[string]*looker{
	"grep": {value: "eABCmdD", free: 1, reads: true}, "rg": {not: `^--(pre|host|search-z)|^-\w*z`, value: "eABCmgtTjM", free: 1, reads: true},
	"cat": {reads: true}, "head": {value: "nc", reads: true}, "tail": {value: "ncbs", reads: true}, "cut": {value: "dfbc", reads: true}, "tr": {free: 9},
	"sort": {not: `^-\w*o|^--(o|co)`, value: "ktTS", reads: true}, "uniq": {value: "fsw", most: 1, reads: true}, "nl": {value: "bvwsni", reads: true}, "tac": {reads: true}, "rev": {reads: true},
	"column": {value: "sco", reads: true}, "paste": {value: "d", reads: true}, "fold": {value: "w", reads: true}, "diff": {value: "UCIx", reads: true}, "comm": {reads: true}, "cmp": {reads: true},
	"jq": {free: 1, reads: true}, "xxd": {not: `^-\w*r`, value: "lscg", most: 1, reads: true}, "hexdump": {value: "nse", reads: true}, "od": {value: "AtjNw", reads: true}, "strings": {value: "n", reads: true},
	"base64": {not: `^-\w*o|^--o`, value: "bw", reads: true}, "zcat": {reads: true}, "gzcat": {reads: true}, "bat": {not: `^--(pager|paging|dif)|^-\w*P`, reads: true},

	"ls": {}, "eza": {}, "stat": {}, "du": {}, "df": {}, "wc": {}, "file": {not: `^-\w*[Cf]|^--(co|f)`}, "tree": {not: `^-\w*[oR]`}, "basename": {}, "dirname": {}, "realpath": {}, "readlink": {}, "pwd": {},
	"md5": {}, "md5sum": {}, "shasum": {}, "sha1sum": {}, "sha256sum": {}, "cksum": {}, "mdls": {}, "mdfind": {}, "locate": {}, "whereis": {}, "which": {}, "type": {},
	"echo": {}, "printf": {not: `^-\w*v`}, "true": {}, "false": {}, ":": {}, "test": {}, "[": {}, "[[": {}, "sleep": {}, "seq": {}, "exit": {}, "break": {}, "continue": {}, "wait": {},
	"whoami": {}, "id": {}, "groups": {}, "who": {}, "w": {}, "uptime": {}, "uname": {}, "arch": {}, "nproc": {}, "free": {}, "sw_vers": {}, "vm_stat": {}, "system_profiler": {}, "ioreg": {}, "lsof": {}, "pgrep": {}, "ps": {not: `^[^-]*e|^-\w*E`},
	"man": {not: `^-\w*[PHC]|^--`}, "whatis": {}, "tldr": {},
}

func init() {
	for _, t := range lookers {
		if t.not != "" {
			t.no = regexp.MustCompile(t.not)
		}
	}
}

// verbs are programs that only look with these words first.
var verbs = map[string]*regexp.Regexp{
	"gh":        regexp.MustCompile(`^(pr|issue|release|run|repo|workflow|gist|label|cache) (view|list|status|diff|checks)( |$)`),
	"brew":      regexp.MustCompile(`^(list|ls|info|search|outdated|deps|leaves|--prefix|config|doctor)( |$)`),
	"npm":       regexp.MustCompile(`^(ls|list|view|outdated|root|prefix|--version|-v)( |$)`),
	"pip":       regexp.MustCompile(`^(list|show|freeze|--version)( |$)`),
	"docker":    regexp.MustCompile(`^(ps|images|logs|inspect|stats|version|info|(container|image|volume|network) (ls|list|inspect))( |$)`),
	"launchctl": regexp.MustCompile(`^(list|print|print-disabled)( |$)`),
	"diskutil":  regexp.MustCompile(`^(list|info|apfs list)( |$)`),
	"defaults":  regexp.MustCompile(`^(read|read-type|domains|find)( |$)`),
	"plutil":    regexp.MustCompile(`^(-p|-lint) `),
	"tar":       regexp.MustCompile(`^-?[jzJv]*t[jzJv]*f? [^-]*$`),
	"unzip":     regexp.MustCompile(`^-[lZ] [^-]*$`),
	"set":       regexp.MustCompile(`^-[euxo]+( pipefail)?$`),
	"date":      regexp.MustCompile(`^(-j .*|((-u|-R|-I\w*|-[rdv] [^+]\S*( \S+)*|-v[+-]?\w+) ?)*(\+.*)?)$`),
	"hostname":  regexp.MustCompile(`^(-[sfI])?$`),
	"sysctl":    regexp.MustCompile(`^(-[aneNX]+ )*[\w. -]*$`),
}
var sysctlSets = regexp.MustCompile(`(^| )-\w*[wpf]`)

var (
	gitLooks = map[string]bool{"status": true, "log": true, "show": true, "diff": true, "blame": true, "rev-parse": true, "ls-files": true, "ls-tree": true, "describe": true, "shortlog": true, "cat-file": true, "rev-list": true, "merge-base": true, "name-rev": true, "count-objects": true, "for-each-ref": true, "grep": true}
	gitNames = map[string]bool{"status": true, "ls-files": true, "ls-tree": true, "describe": true, "rev-parse": true, "count-objects": true, "for-each-ref": true, "branch": true, "tag": true, "remote": true, "stash": true, "worktree": true, "commit": true}
	gitMore  = regexp.MustCompile(`^--(ou|ext|textc|filters|open)|^-O`)
	gitForms = regexp.MustCompile(`^(branch( (-[arv]+|--(list|all|remotes|show-current|merged|no-merged|contains)(=\S+)?))*|tag( (-l|--list|-n\d*|--sort=\S+)( .*)?)?|remote( (-v|show|get-url)( .*)?)?|stash (list|show)( .*)?|worktree list( .*)?|config (--get|--get-all|--list|-l|get|list)( .*)?|reflog( show.*)?)$`)
	findMore = regexp.MustCompile(`^-(delete|ok|okdir|fls|fprint\w*|files0-from|rm)$`)
	awkMore  = regexp.MustCompile(`system|getline|[|>@]|close|fflush`)
	sedLooks = regexp.MustCompile(`^\s*` + sedOne + `(\s*[;\n]\s*` + sedOne + `)*\s*;?\s*$`)
)

const sedAt = `(\d+|\$|/([^/\\\n]|\\.)*/)`
const sedOne = `(` + sedAt + `(,` + sedAt + `)?\s*!?\s*)?([pdqgGhHxlnNDP=]|s/([^/\\\n]|\\.)*/([^/\\\n]|\\.)*/[gIp\d]*|s\|([^|\\\n]|\\.)*\|([^|\\\n]|\\.)*\|[gIp\d]*|s#([^#\\\n]|\\.)*#([^#\\\n]|\\.)*#[gIp\d]*|s,([^,\\\n]|\\.)*,([^,\\\n]|\\.)*,[gIp\d]*)`

func (p *shReader) only(name string, args []shWord, fed bool) bool {
	if m := binDirs.FindStringSubmatch(name); m != nil {
		name = m[2]
	}
	if len(args) == 1 && args[0].s == "--help" && plainArg.MatchString(name) {
		return true
	}
	joined := make([]string, len(args))
	for i, a := range args {
		joined[i] = a.s
	}
	line := strings.Join(joined, " ")
	switch name {
	case "rm", "rmdir":
		return scraps(args)
	case "command", "nice", "timeout", "gtimeout", "egrep", "fgrep", "zgrep", "xargs", "find", "gfind", "fd", "git", "awk", "gawk", "sed", "gsed", "pip3":
	default:
		if t := lookers[name]; t != nil {
			return p.reads(t, args, fed, name == "rg")
		}
		if name == "sysctl" && sysctlSets.MatchString(line) {
			return false
		}
		if v := verbs[name]; v != nil && v.MatchString(line) {
			if name == "defaults" || name == "plutil" || name == "gh" || name == "docker" {
				p.opens = append(p.opens, args...)
			}
			return true
		}
		return false
	}
	switch name {
	case "pip3":
		return verbs["pip"].MatchString(line)
	case "egrep", "fgrep", "zgrep":
		return p.reads(lookers["grep"], args, fed, false)
	case "command":
		if len(args) > 0 && (args[0].s == "-v" || args[0].s == "-V") {
			return true
		}
		return p.wraps(args, fed)
	case "nice", "timeout", "gtimeout":
		if name == "nice" && len(args) > 1 && args[0].s == "-n" {
			args = args[2:]
		} else if name != "nice" && len(args) > 0 {
			args = args[1:]
		}
		return p.wraps(args, fed)
	case "xargs":
		for len(args) > 0 && strings.HasPrefix(args[0].s, "-") {
			f := args[0].s
			args = args[1:]
			if regexp.MustCompile(`^-([0rtx]+|[nPLIds]\S+|0?r?[nPL]\d+)$`).MatchString(f) {
				continue
			}
			if !regexp.MustCompile(`^-[0rtx]*[nPLIds]$`).MatchString(f) || len(args) == 0 {
				return false
			}
			args = args[1:]
		}
		return len(args) == 0 || p.wraps(append(append([]shWord{}, args...), shWord{"{}", true}), false)
	case "find", "gfind":
		for i := 0; i < len(args); i++ {
			if findMore.MatchString(args[i].s) {
				return false
			}
			if args[i].s != "-exec" && args[i].s != "-execdir" {
				continue
			}
			var run []shWord
			for i++; i < len(args) && args[i].s != ";" && !(args[i].s == "+" && len(run) > 0 && run[len(run)-1].s == "{}"); i++ {
				run = append(run, shWord{args[i].s, args[i].moves || strings.Contains(args[i].s, "{}")})
			}
			if i == len(args) || !p.wraps(run, false) {
				return false
			}
		}
		return true
	case "fd":
		for _, a := range args {
			if regexp.MustCompile(`^-\w*[xX]|^--e`).MatchString(a.s) && !strings.HasPrefix(a.s, "--exclude") && !strings.HasPrefix(a.s, "--extension") {
				return false
			}
		}
		return true
	case "git":
		for len(args) > 0 && (args[0].s == "--no-pager" || args[0].s == "-P" || args[0].s == "-C" && len(args) > 1) {
			if args[0].s == "-C" {
				p.cds = append(p.cds, args[1])
				args = args[1:]
			}
			args = args[1:]
		}
		if len(args) == 0 {
			return true
		}
		sub := args[0].s
		if !gitNames[sub] { // it can show what's in any file there
			p.opens = append(p.opens, shWord{s: "."})
			for _, a := range args[1:] {
				if !strings.HasPrefix(a.s, "-") && sub != "grep" {
					p.opens = append(p.opens, a)
				}
			}
		}
		if sub == "commit" { // its message is only words, and it can be undone
			return true
		}
		for _, a := range args {
			if gitMore.MatchString(a.s) {
				return false
			}
		}
		return gitLooks[sub] || gitForms.MatchString(strings.Join(joined[len(joined)-len(args):], " "))
	case "awk", "gawk":
		for len(args) > 1 && regexp.MustCompile(`^-[Fv]`).MatchString(args[0].s) {
			if len(args[0].s) == 2 {
				args = args[1:]
			}
			args = args[1:]
		}
		if len(args) == 0 || args[0].moves || strings.HasPrefix(args[0].s, "-") || awkMore.MatchString(args[0].s) {
			return false
		}
		p.opens = append(p.opens, args[1:]...)
		return true
	}
	// sed
	script := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a.s == "-e" && i+1 < len(args):
			i++
			a = args[i]
			script = true
		case regexp.MustCompile(`^-[nEru]+$`).MatchString(a.s):
			continue
		case strings.HasPrefix(a.s, "-"):
			return false
		case script:
			p.opens = append(p.opens, a)
			continue
		}
		if script = true; a.moves || !sedLooks.MatchString(a.s) {
			return false
		}
	}
	return script
}

var (
	// one thing right in the temp folder, by its name. Not deeper: a link in there could lead anywhere, and rm only removes the link itself.
	scrap    = regexp.MustCompile(`^(/private)?/tmp/\w[\w.-]*$`)
	psScraps = regexp.MustCompile(`(?i)^(\s*(-(recurse|force|r|fo|path|literalpath|confirm:\$false)|-(erroraction|ea) (silentlycontinue|ignore|0)|\$env:te?mp\\\w[\w.-]*)(\s|$))+$`)
)

// scraps says whether rm only takes away scratch files. The system throws those out by itself, so nobody has to be asked.
func scraps(args []shWord) bool {
	n := 0
	for _, a := range args {
		if a.moves || !strings.HasPrefix(a.s, "-") && (!scrap.MatchString(a.s) || strings.Contains(a.s, "/tmp/tmux-")) { // tmux keeps its open sessions there
			return false
		}
		if !strings.HasPrefix(a.s, "-") {
			n++
		}
	}
	return n > 0
}

// wraps is for a program that starts another one.
func (p *shReader) wraps(run []shWord, fed bool) bool {
	return len(run) > 0 && !run[0].moves && p.only(run[0].s, run[1:], fed)
}

func (p *shReader) reads(t *looker, args []shWord, fed, here bool) bool {
	free, files, flags := t.free, 0, true
	for i := 0; i < len(args); i++ {
		a := args[i]
		if t.no != nil && flags && t.no.MatchString(a.s) {
			return false
		}
		if flags && a.s == "--" {
			flags = false
			continue
		}
		if flags && len(a.s) > 1 && a.s[0] == '-' {
			long := strings.HasPrefix(a.s, "--")
			if t.reads && keepsKeys(a.s) && !strings.HasPrefix(a.s, "--exclude") && !strings.HasPrefix(a.s, "--include") {
				p.opens = append(p.opens, a)
			}
			last := a.s[len(a.s)-1:]
			if !long && strings.ContainsAny(a.s, "ef") && t.free == 1 || strings.HasPrefix(a.s, "--regexp") || strings.HasPrefix(a.s, "--file=") {
				free = 0 // the pattern is in the flag, so every word is a file
			}
			here = here || t.free == 1 && t.reads && (!long && strings.ContainsAny(a.s, "rR") || strings.HasPrefix(a.s, "--rec") || strings.HasPrefix(a.s, "--deref"))
			if !long && strings.Contains(t.value, last) && !strings.ContainsAny(a.s, "0123456789") {
				i++
			}
			continue
		}
		if free > 0 {
			free--
			continue
		}
		if files++; t.reads && a.s != "-" {
			p.opens = append(p.opens, a)
		}
	}
	if here && files == 0 && !fed {
		p.opens = append(p.opens, shWord{s: "."})
	}
	return t.most == 0 || files <= t.most
}

// ---- Luau, which Roblox Studio runs for a bot ----

var (
	luaWords = regexp.MustCompile(`(?s)--\[\[.*?\]\]|--[^\n]*|"(\\.|[^"\\\n])*"|'(\\.|[^'\\\n])*'`)
	luaSets  = regexp.MustCompile(`[.\]]\s*\w*\s*([-+*/%^]|\.\.)?=[^=]`) // a property, or something in a table
	luaCalls = regexp.MustCompile(`([:.]?)\s*(\w+)\s*[({"]`)
	luaOdd   = regexp.MustCompile("[\\])]\\s*[({\"]|\\[=*\\[|`|::")
	luaFuncs = regexp.MustCompile(`\bfunction\s+(\w+)\s*\(|\blocal\s+(\w+)\s*=\s*function\b`)
	luaMild  = named(`getchildren getdescendants getservice findfirstchild findfirstchildofclass findfirstchildwhichisa findfirstancestor findfirstancestorofclass findfirstancestorwhichisa waitforchild isa isdescendantof isancestorof getfullname getattribute getattributes gettags hastag getdebugid
		getpivot getboundingbox getextentssize sub gsub gmatch match find lower upper split format rep len byte char reverse concat insert sort unpack clone freeze floor ceil abs min max round sqrt clamp time clock date
		print warn pairs ipairs next type typeof tostring tonumber select error assert function if elseif and or not return while until in then else do local for repeat end`)
)

// luaLooks says whether the code for an app's tool only reads the place it's in. It has to know every call in it.
func luaLooks(args string) bool {
	var a map[string]any
	if json.Unmarshal([]byte(args), &a) != nil {
		return false
	}
	code := ""
	for k, v := range a {
		if s, ok := v.(string); ok && regexp.MustCompile(`(?i)^(code|source|script|luau?|command)$`).MatchString(k) {
			code += s + "\n"
		}
	}
	code = luaWords.ReplaceAllStringFunc(code, func(s string) string {
		if s[0] == '-' {
			return " "
		}
		return `""`
	})
	if strings.TrimSpace(code) == "" || luaSets.MatchString(code) || luaOdd.MatchString(code) {
		return false
	}
	own := map[string]bool{}
	for _, m := range luaFuncs.FindAllStringSubmatch(code, -1) {
		own[m[1]+m[2]] = true
	}
	for _, m := range luaCalls.FindAllStringSubmatch(code, -1) {
		if !luaMild[strings.ToLower(m[2])] && !(m[1] == "" && own[m[2]]) || strings.EqualFold(m[2], "clone") && m[1] == ":" {
			return false
		}
	}
	return true
}

// ---- PowerShell ----

var (
	psNames = named(`get-childitem gci dir ls get-item gi get-itemproperty gp test-path resolve-path split-path join-path convert-path get-filehash get-acl get-location pwd gl
		select-object select sort-object sort where-object where ? measure-object measure group-object group compare-object get-unique get-member gm format-table ft format-list fl format-wide fw out-string out-null out-host
		write-output write-host echo get-date get-process gps ps get-service gsv get-command gcm get-help get-computerinfo get-host get-culture get-timezone get-volume get-disk get-physicaldisk get-partition get-psdrive
		get-ciminstance gcim get-wmiobject gwmi get-hotfix get-package get-appxpackage get-scheduledtask get-netipaddress get-netadapter get-nettcpconnection get-pnpdevice get-winevent get-eventlog get-counter get-module
		test-connection test-netconnection resolve-dnsname convertto-json convertfrom-json convertto-csv start-sleep sleep measure-command get-tpm confirm-securebootuefi set-location cd whoami tasklist systeminfo hostname`)
	psReads  = named(`get-content gc cat type select-string sls import-csv format-hex fhx`)
	psEach   = regexp.MustCompile(`(?i)^(foreach-object|foreach|%)\s*(-(process|begin|end|parallel))?$`)
	psKey    = regexp.MustCompile(`(?i)^(if|elseif|else|foreach|for|while|do|until|return|in|try|catch|finally|begin|process|end)\b\s*`)
	psSet    = regexp.MustCompile(`^(\$\w+|\w+)\s*[+-]?=\s*`)
	psNull   = regexp.MustCompile(`(?i)[1-6*]?>\s*\$null\b|[2-6*]>&1`)
	psTypes  = regexp.MustCompile(`(?i)\[(system\.)?(math|datetime|timespan|string|version|io\.path)\]::\w+|\[(system\.)?environment\]::(get\w+|osversion|machinename|username|processorcount|newline)\b`)
	psCalls  = regexp.MustCompile(`\.(\w+)\s*\(`)
	psOdd    = regexp.MustCompile(`\.[\x01$({]`) // a method by a name that isn't written out
	psMild   = named(`tostring contains startswith endswith substring replace split trim trimstart trimend tolower toupper tolowerinvariant toupperinvariant indexof lastindexof padleft padright adddays addhours addminutes addseconds addmonths subtract equals compareto gettype touniversaltime tolocaltime`)
	psInsert = regexp.MustCompile(`(?i)\$\w+(:\w+)?|\.\w+|-\w+|\[[\w.\[\]]*\]|\b\d+(\.\d+)?([kmgt]b)?\b`)
	psSplit  = regexp.MustCompile(`&&|\|\||[|;{}()\n]`)
	bareWord = regexp.MustCompile(`[A-Za-z&]`)
)

func named(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

const inQuotes = "\x01" // stands for something in quotes

func psRest(cmd string) string {
	left, done, reads := "", true, false
	from, depth := 0, 0
	var flat strings.Builder
	var said []string // what was in the quotes
	fine := true
	end := func(to int) {
		looks, set, read := psLooks(flat.String(), said)
		looks = looks && fine
		reads, done = reads || read, done && looks
		if !looks || set {
			left += cmd[from:to]
		}
		from, said, fine = to, nil, true
		flat.Reset()
	}
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		switch c {
		case '`', 0, 1:
			return cmd
		case '\'', '"':
			if i > 0 && cmd[i-1] == '@' {
				return cmd
			}
			var q strings.Builder
			for i++; ; i++ {
				if i >= len(cmd) {
					return cmd
				}
				if cmd[i] == c {
					if i+1 < len(cmd) && cmd[i+1] == c {
						i++
					} else {
						break
					}
				}
				if c == '"' && cmd[i] == '`' && i+1 < len(cmd) {
					i++
				} else if c == '"' && strings.HasPrefix(cmd[i:], "$(") {
					n := closing(cmd[i+1:])
					if n < 0 {
						return cmd
					}
					in := cmd[i+2 : i+1+n]
					if psRest(in) != "" {
						fine = false
					}
					q.WriteString("$x")
					i += n + 1
					continue
				}
				q.WriteByte(cmd[i])
			}
			said = append(said, q.String())
			flat.WriteString(inQuotes)
			continue
		case '#':
			if i > 0 && cmd[i-1] == '<' {
				return cmd
			}
			if i == 0 || strings.IndexByte(" \t\n;{(", cmd[i-1]) >= 0 {
				for i+1 < len(cmd) && cmd[i+1] != '\n' {
					i++
				}
				continue
			}
		case '{', '(':
			depth++
		case '}', ')':
			depth--
		}
		if flat.WriteByte(c); depth == 0 && (c == ';' || c == '\n' && !strings.HasSuffix(strings.TrimSpace(flat.String()), "|")) {
			end(i + 1)
		}
	}
	if depth != 0 {
		return cmd
	}
	end(len(cmd))
	if reads && keepsKeys(cmd) {
		return cmd
	}
	if done {
		return ""
	}
	return left
}

// closing finds the ) that belongs to the ( at the start.
func closing(s string) int {
	depth, quote := 0, byte(0)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func psLooks(s string, said []string) (looks, set, reads bool) {
	s = psTypes.ReplaceAllString(psNull.ReplaceAllString(s, ""), "1")
	if strings.Contains(s, "::") || strings.Contains(s, ">") || strings.Contains(s, "<") {
		return false, false, false
	}
	if psOdd.MatchString(s) {
		return false, false, false
	}
	for _, m := range psCalls.FindAllStringSubmatch(s, -1) {
		if !psMild[strings.ToLower(m[1])] {
			return false, false, false
		}
	}
	for _, f := range psSplit.Split(s, -1) {
		quoted := said[:min(len(said), strings.Count(f, inQuotes))]
		said = said[len(quoted):]
		for f = strings.TrimSpace(f); ; f = strings.TrimSpace(f) {
			if k := psKey.FindString(f); k != "" && !psEach.MatchString(f) {
				f = f[len(k):]
			} else if m := psSet.FindString(f); m != "" {
				set, f = true, f[len(m):]
			} else if m := regexp.MustCompile(`^\$\w+\s+in\s+`).FindString(f); m != "" {
				f = f[len(m):]
			} else {
				break
			}
		}
		if f == "" || psEach.MatchString(f) {
			continue
		}
		if strings.HasPrefix(f, "@") || strings.IndexByte("$-+*/%,.[\x01!0123456789", f[0]) >= 0 {
			if bareWord.MatchString(psInsert.ReplaceAllString(f, "")) || strings.Contains(f, "=") || strings.HasPrefix(f, ". ") || strings.HasPrefix(f, `.\`) || strings.HasPrefix(f, "./") || strings.HasPrefix(f, "%") {
				return false, set, reads
			}
			continue
		}
		if strings.Contains(f, "&") {
			return false, set, reads
		}
		name, rest, _ := strings.Cut(f, " ")
		name = strings.ToLower(name)
		switch {
		case psReads[name]:
			reads = true
		case name == "set-location" || name == "cd":
			set = true
		case psNames[name]:
			if name == "hostname" && rest != "" {
				return false, set, reads
			}
		case name == "remove-item" || name == "rm" || name == "ri" || name == "del" || name == "rd" || name == "rmdir":
			for _, q := range quoted {
				rest = strings.Replace(rest, inQuotes, q, 1)
			}
			if !psScraps.MatchString(rest) {
				return false, set, reads
			}
		case name == "git" || name == "gh" || name == "npm" || name == "pip" || name == "docker" || name == "rg":
			var ws []shWord
			for _, w := range strings.Fields(rest) {
				for strings.Contains(w, inQuotes) && len(quoted) > 0 {
					w, quoted = strings.Replace(w, inQuotes, quoted[0], 1), quoted[1:]
				}
				ws = append(ws, shWord{s: w})
			}
			p := &shReader{}
			if !p.only(name, ws, false) {
				return false, set, reads
			}
			reads = reads || len(p.opens) > 0
		default:
			return false, set, reads
		}
	}
	return true, set, reads
}
