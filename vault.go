package main

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// Key says what a vault entry is. The value itself stays sealed in Store.Vault under the name commands use.
type Key struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
	User  string `json:"user"`
	Site  string `json:"site"`
	T     int64  `json:"t"`
	Used  int64  `json:"used"`
	By    string `json:"by"`              // the bot that used it last
	Login bool   `json:"login,omitempty"` // for signing in to its website and nothing else, so commands don't get it
}

var notName = regexp.MustCompile(`[^A-Z0-9]+`)

// envName turns "My GitHub key" into MY_GITHUB_KEY.
func envName(s string) string {
	n := strings.Trim(notName.ReplaceAllString(strings.ToUpper(s), "_"), "_")
	if n == "" || n[0] <= '9' {
		n = strings.TrimSuffix("KEY_"+n, "_")
	}
	return n
}

// plainName turns GITHUB_TOKEN back into words, for entries a bot asked for.
func plainName(id string) string {
	ws := strings.Fields(strings.ToLower(strings.ReplaceAll(id, "_", " ")))
	for i, w := range ws {
		if s := map[string]string{"api": "API", "id": "ID", "url": "URL", "github": "GitHub", "openai": "OpenAI", "youtube": "YouTube", "aws": "AWS", "ssh": "SSH", "smtp": "SMTP"}[w]; s != "" {
			ws[i] = s
		} else if i == 0 {
			ws[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(ws, " ")
}

func siteOf(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	s, _, _ = strings.Cut(s, "/")
	return strings.TrimPrefix(s, "www.")
}

// keyFor returns the description of an entry, making one for entries from before there were any. Call with the lock held.
func keyFor(id string) *Key {
	k := S.Keys[id]
	if k == nil {
		k = &Key{Label: plainName(id), T: time.Now().UnixMilli()}
		S.Keys[id] = k
	}
	return k
}

func vaultList() []Key {
	out := []Key{}
	for id := range S.Vault {
		k := Key{Label: plainName(id)}
		if x := S.Keys[id]; x != nil {
			k = *x
		}
		k.ID = id
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return strings.ToLower(out[a].Label) < strings.ToLower(out[b].Label) })
	return out
}
