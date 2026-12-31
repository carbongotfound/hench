package main

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

// Every bot has one skill about Hench itself. Nobody writes it: it's read from the code of the settings, so it can't get old.
const (
	helpName = "Hench help"
	repo     = "carbongotfound/hench"
)

var (
	helpTab  = regexp.MustCompile(`(?m)^  (\w+): \['\w+', '([^']+)', `)                                                                                                                             // a tab in TABS, forms.js
	helpPage = regexp.MustCompile(`(?m)^  const (settings|knowledge|routines|usage) = \(\) => `)                                                                                                    // a page of one bot, page.js
	helpPart = regexp.MustCompile(`(?:^|[^\w.])(gr|ln)\($`)                                                                                                                                         // what the words that follow are for
	helpBot  = map[string][2]string{"settings": {"setup", "Bot settings, Setup"}, "knowledge": {"knows", "Bot settings, Knows"}, "routines": {"routines", "Routines"}, "usage": {"usage", "Usage"}} // its code name to its link and title
)

// spoken gives the words people see in a piece of the code: settings as a list, with their explanations and choices behind them.
func spoken(js string) string {
	var out strings.Builder
	seen := map[string]bool{}
	for i := 0; i < len(js); i++ {
		q := js[i]
		if q == '/' && strings.HasPrefix(js[i:], "// ") {
			n := strings.IndexByte(js[i:], '\n')
			if n < 0 {
				break
			}
			i += n
			continue
		}
		if q != '\'' && q != '"' && q != '`' {
			continue
		}
		before := js[max(0, i-12):i]
		var word strings.Builder
		for i++; i < len(js) && js[i] != q; i++ {
			switch {
			case js[i] == '\\' && i+1 < len(js):
				i++
				word.WriteByte(js[i])
			case q == '`' && strings.HasPrefix(js[i:], "${"): // a value from the app, like a computer's name
				for deep := 0; i < len(js); i++ {
					if js[i] == '{' {
						deep++
					} else if js[i] == '}' {
						if deep--; deep == 0 {
							break
						}
					}
				}
				word.WriteString("…")
			default:
				word.WriteByte(js[i])
			}
		}
		w, part := strings.TrimSpace(word.String()), helpPart.FindStringSubmatch(before)
		if len(w) < 2 || w[0] < 'A' || w[0] > 'Z' || part == nil && seen[w] { // the rest is for the computer
			continue
		}
		seen[w] = true
		switch {
		case part == nil:
			out.WriteString(" | " + w)
		case part[1] == "gr":
			out.WriteString("\n" + w + ":")
		default:
			out.WriteString("\n- " + w)
		}
	}
	return strings.TrimLeft(out.String(), "\n |")
}

// pieces cuts code where each match starts.
func pieces(js string, at *regexp.Regexp, do func(m []string, body string)) {
	ms := at.FindAllStringSubmatchIndex(js, -1)
	for i, m := range ms {
		end := len(js)
		if i+1 < len(ms) {
			end = ms[i+1][0]
		}
		var g []string
		for j := 2; j < len(m); j += 2 {
			g = append(g, js[m[j]:m[j+1]])
		}
		do(g, js[m[1]:end])
	}
}

func between(s, from, to string) string {
	_, s, _ = strings.Cut(s, from)
	s, _, _ = strings.Cut(s, to)
	return s
}

func code(name string) string { b, _ := ui.ReadFile("ui/" + name); return string(b) }

// help is that skill. With a word behind its name it searches all of the window's code instead. Call with the lock held.
func help(word string) string {
	var s strings.Builder
	if word != "" {
		all, _ := ui.ReadDir("ui")
		for _, f := range all {
			if !strings.HasSuffix(f.Name(), ".js") {
				continue
			}
			for _, l := range strings.Split(code(f.Name()), "\n") {
				if i := strings.Index(strings.ToLower(l), strings.ToLower(word)); i >= 0 && s.Len() < 8000 {
					fmt.Fprintf(&s, "%s: %s\n", f.Name(), strings.ToValidUTF8(l[max(0, i-300):min(len(l), i+500)], ""))
				}
			}
		}
		if s.Len() == 0 {
			return "Nothing in Hench's code says " + word + "."
		}
		return s.String()
	}
	s.WriteString("From Hench's own code. Only name settings in here, and link the place exactly like below, so a click opens it. You can't change them yourself. \"" + helpName + " pin\" as the name searches the code for a word, if this isn't enough.\n")
	pieces(between(code("forms.js"), "\nconst TABS = {", "\nexport function settings("), helpTab, func(m []string, body string) {
		fmt.Fprintf(&s, "\n# [Settings, %s](hench:%s)\n%s\n", m[1], m[0], spoken(body))
	})
	pieces(between(code("page.js"), "export function botPage(", "\n  return "), helpPage, func(m []string, body string) {
		fmt.Fprintf(&s, "\n# In a bot's window: [%s](hench:%s)\n%s\n", helpBot[m[0]][1], helpBot[m[0]][0], spoken(body))
	})
	fmt.Fprintf(&s, "\n# [Connect apps](hench:apps), also [Skills](hench:skills) and [Bot templates](hench:templates)\n%s\n", spoken(between(code("apps.js"), "\nconst APPS = ", "\nexport function skill(")))

	s.WriteString("\n# Reporting a bug in Hench\nSay what you do, what happens, what should, the version and the system. It's public: no names, chats, paths or keys. Use gh issue create -R " + repo + " --title --body. Not signed in? Give this link, filled in: https://github.com/" + repo + "/issues/new?title=&body=\n")

	list := func(what string, l []string) {
		if len(l) == 0 {
			l = []string{"none"}
		}
		fmt.Fprintf(&s, "- %s: %s\n", what, strings.Join(l, ", "))
	}
	fmt.Fprintf(&s, "\n# Right now\n- Version %s, bots live on %s (%s)\n", version, S.Cfg.Name, system(runtime.GOOS))
	var ai, pcs, apps []string
	for _, p := range S.Cfg.Providers {
		ai = append(ai, p.Name)
	}
	for _, d := range S.Cfg.Devices {
		pcs = append(pcs, d.Name)
	}
	for _, a := range S.Cfg.Apps {
		apps = append(apps, a.Name)
	}
	list("AI", ai)
	list("Linked computers", pcs)
	list("Connected apps", apps)
	if S.Plan.Session != nil {
		fmt.Fprintf(&s, "- 5-hour limit of the Claude plan: %s\n", S.Plan.Session)
	}
	if S.Plan.Week != nil {
		fmt.Fprintf(&s, "- Weekly limit of the Claude plan: %s\n", S.Plan.Week)
	}
	return s.String()
}
