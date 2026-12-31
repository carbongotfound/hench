package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

// public only connects to addresses on the open internet, so a web page can't send a bot to your router or to Hench itself.
var public = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{
		Proxy:             nil,
		ForceAttemptHTTP2: true,
		IdleConnTimeout:   20 * time.Second,
		DialContext: (&net.Dialer{Timeout: 15 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
			host, _, _ := net.SplitHostPort(addr)
			if ip := net.ParseIP(host); ip == nil || !openIP(ip) {
				return errors.New("that address is on your private network")
			}
			return nil
		}}).DialContext,
	},
}

func openIP(ip net.IP) bool {
	if v := ip.To4(); v != nil && (v[0] == 0 || v[0] >= 240 || v[0] == 100 && v[1]&0xc0 == 64) {
		return false
	}
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified())
}

func getPublic(ctx context.Context, u string, limit int64, head ...string) ([]byte, string, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, "", err
	}
	if q.URL.Scheme != "http" && q.URL.Scheme != "https" {
		return nil, "", errors.New("only http and https links work")
	}
	q.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36")
	q.Header.Set("Accept-Language", "en")
	for i := 0; i+1 < len(head); i += 2 {
		q.Header.Set(head[i], head[i+1])
	}
	res, err := public.Do(q)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if res.StatusCode >= 400 {
		return b, "", fmt.Errorf("the site answered %d", res.StatusCode)
	}
	return b, res.Header.Get("Content-Type"), err
}

var (
	junk   = regexp.MustCompile(`(?is)<(script|style|noscript|svg|template|iframe|nav|footer)\b.*?</(script|style|noscript|svg|template|iframe|nav|footer)>|<!--.*?-->`)
	breaks = regexp.MustCompile(`(?i)</?(p|div|br|li|tr|h[1-6]|section|article|ul|ol|table|blockquote|pre|header|main|dt|dd|figure)\b[^>]*>`)
	cells  = regexp.MustCompile(`(?i)</t[dh]>`)
	tags   = regexp.MustCompile(`(?s)<[^>]+>`)
	blanks = regexp.MustCompile(`[ \t\r\f\x{a0}]+`)
	lines  = regexp.MustCompile(`\n\s*\n+`)
	titleR = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	mainR  = regexp.MustCompile(`(?is)<(main|article)\b[^>]*>(.*)</(main|article)>`)
)

// pageText strips a page to its words, which is usually a tenth of the tokens or less.
func pageText(b []byte, ct string) string {
	s := strings.ToValidUTF8(string(b), "")
	if !strings.Contains(ct, "html") && !strings.Contains(strings.ToLower(s[:min(len(s), 500)]), "<html") {
		return s
	}
	title := ""
	if m := titleR.FindStringSubmatch(s); m != nil {
		title = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	s = junk.ReplaceAllString(s, " ")
	if m := mainR.FindStringSubmatch(s); m != nil && len(m[2]) > 1500 {
		s = m[2]
	}
	s = cells.ReplaceAllString(s, " | ")
	s = breaks.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tags.ReplaceAllString(s, ""))
	s = blanks.ReplaceAllString(s, " ")
	s = strings.TrimSpace(lines.ReplaceAllString(s, "\n"))
	if title != "" {
		s = title + "\n" + s
	}
	return s
}

func plain(s string) string {
	return strings.TrimSpace(blanks.ReplaceAllString(html.UnescapeString(tags.ReplaceAllString(s, "")), " "))
}

func (r *Run) tWeb(a map[string]any) (string, error) {
	q := strings.TrimSpace(argStr(a, "q"))
	ctx, cancel := context.WithTimeout(r.ctx, 45*time.Second)
	defer cancel()
	if strings.HasPrefix(q, "http://") || strings.HasPrefix(q, "https://") {
		b, ct, err := getPublic(ctx, q, 8<<20)
		if err != nil {
			return "", err
		}
		text := ""
		if strings.Contains(ct, "pdf") || bytes.HasPrefix(b, []byte("%PDF")) {
			text, err = pdfText(bytes.NewReader(b), int64(len(b)))
			if err != nil {
				return "", err
			}
		} else {
			text = pageText(b, ct)
		}
		rs := []rune(text)
		from, _ := strconv.Atoi(argStr(a, "from"))
		if from > 0 && from >= len(rs) {
			return "(end of page)", nil
		}
		rs = rs[max(0, from):]
		if n := toolMax - 200; len(rs) > n {
			return string(rs[:n]) + fmt.Sprintf("\n[more: from=%d]", from+n), nil
		}
		if len(rs) == 0 {
			return "The page has no readable text; it probably needs a real browser.", nil
		}
		return string(rs), nil
	}
	S.Lock()
	key := unseal(S.Cfg.SearchKey)
	S.Unlock()
	var sb strings.Builder
	if key != "" {
		b, _, err := getPublic(ctx, "https://api.search.brave.com/res/v1/web/search?count=8&q="+url.QueryEscape(q), 2<<20, "X-Subscription-Token", key)
		if err != nil {
			return "", errors.New("Brave Search: " + err.Error())
		}
		var o struct {
			Web struct {
				Results []struct{ Title, URL, Description string } `json:"results"`
			} `json:"web"`
		}
		json.Unmarshal(b, &o)
		for _, x := range o.Web.Results {
			fmt.Fprintf(&sb, "%s\n%s\n%s\n\n", plain(x.Title), x.URL, clip(plain(x.Description), 240))
		}
	} else {
		for _, base := range []string{"https://lite.duckduckgo.com/lite/?q=", "https://html.duckduckgo.com/html/?q="} {
			b, _, err := getPublic(ctx, base+url.QueryEscape(q), 2<<20)
			if err != nil {
				continue
			}
			if out := results(string(b)); out != "" {
				sb.WriteString(out)
				break
			}
		}
	}
	if sb.Len() == 0 {
		return "", errors.New("the search came back empty. The free search may be rate-limited; a Brave Search key in Settings fixes that")
	}
	return sb.String(), nil
}

var ddgLink = regexp.MustCompile(`(?s)<a([^>]*class=["'](?:result-link|result__a)["'][^>]*)>(.*?)</a>`)
var ddgText = regexp.MustCompile(`(?s)class=["']result(?:-|__)snippet["'][^>]*>(.*?)</(?:td|a)>`)
var href = regexp.MustCompile(`href=["']([^"']+)["']`)

// results reads both of DuckDuckGo's plain pages. Each link's text sits between it and the next link; ads are left out.
func results(page string) string {
	var sb strings.Builder
	at, n := ddgLink.FindAllStringSubmatchIndex(page, -1), 0
	for i, m := range at {
		h := href.FindStringSubmatch(page[m[2]:m[3]])
		if h == nil || n == 8 {
			continue
		}
		to := html.UnescapeString(h[1])
		if u, err := url.Parse(to); err == nil && u.Query().Get("uddg") != "" {
			to = u.Query().Get("uddg")
		}
		if strings.Contains(to, "duckduckgo.com/y.js") || !strings.HasPrefix(to, "http") {
			continue
		}
		end, text := len(page), ""
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		if t := ddgText.FindStringSubmatch(page[m[1]:end]); t != nil {
			text = clip(plain(t[1]), 240)
		}
		fmt.Fprintf(&sb, "%s\n%s\n%s\n\n", plain(page[m[4]:m[5]]), to, text)
		n++
	}
	return sb.String()
}

// ---- reading documents ----

func extract(p string, n int64) (string, error) {
	ext := strings.ToLower(filepath.Ext(p))
	if n > 60<<20 {
		return "", errors.New("the file is too big to read (" + size(n) + ")")
	}
	switch ext {
	case ".pdf":
		f, err := os.Open(p)
		if err != nil {
			return "", err
		}
		defer f.Close()
		return pdfText(f, n)
	case ".docx", ".pptx", ".xlsx":
		return officeText(p, ext)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		if len(b) > 1 && b[0] == 0xff && b[1] == 0xfe { // PowerShell's old default, UTF-16
			var sb strings.Builder
			for i := 2; i+1 < len(b); i += 2 {
				sb.WriteRune(rune(b[i]) | rune(b[i+1])<<8)
			}
			return sb.String(), nil
		}
		if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
			return "", errors.New("that's not a text file")
		}
	}
	return string(b), nil
}

func pdfText(f io.ReaderAt, n int64) (out string, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("couldn't read that PDF")
		}
	}()
	d, err := pdf.NewReader(f, n)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for i := 1; i <= d.NumPage() && sb.Len() < 2<<20; i++ {
		pg := d.Page(i)
		if pg.V.IsNull() {
			continue
		}
		rows, err := pg.GetTextByRow()
		if err != nil {
			continue
		}
		fmt.Fprintf(&sb, "[page %d]\n", i)
		for _, row := range rows {
			for _, w := range row.Content {
				sb.WriteString(w.S)
			}
			sb.WriteByte('\n')
		}
	}
	if strings.TrimSpace(regexp.MustCompile(`\[page \d+\]`).ReplaceAllString(sb.String(), "")) == "" {
		return "", errors.New("this PDF has no text in it, only scanned pictures. Paste a screenshot of the page instead")
	}
	return sb.String(), nil
}

func officeText(p, ext string) (string, error) {
	z, err := zip.OpenReader(p)
	if err != nil {
		return "", err
	}
	defer z.Close()
	want := map[string]string{".docx": "word/document.xml", ".pptx": "ppt/slides/slide", ".xlsx": "xl/worksheets/sheet"}[ext]
	var parts []*zip.File
	var shared []string
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, want) && strings.HasSuffix(f.Name, ".xml") {
			parts = append(parts, f)
		}
		if f.Name == "xl/sharedStrings.xml" {
			shared = xmlRuns(f, "si")
		}
	}
	num := regexp.MustCompile(`\d+`)
	sort.Slice(parts, func(i, j int) bool {
		a, _ := strconv.Atoi(num.FindString(filepath.Base(parts[i].Name)))
		b, _ := strconv.Atoi(num.FindString(filepath.Base(parts[j].Name)))
		return a < b
	})
	var sb strings.Builder
	for i, f := range parts {
		if sb.Len() > 2<<20 {
			break
		}
		switch ext {
		case ".xlsx":
			fmt.Fprintf(&sb, "[sheet %d]\n%s", i+1, sheetText(f, shared))
		case ".pptx":
			fmt.Fprintf(&sb, "[slide %d]\n%s\n", i+1, strings.Join(xmlRuns(f, "p"), "\n"))
		default:
			sb.WriteString(strings.Join(xmlRuns(f, "p"), "\n"))
		}
	}
	return sb.String(), nil
}

// xmlRuns joins the text inside each element called wrap.
func xmlRuns(f *zip.File, wrap string) []string {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	var out []string
	var sb strings.Builder
	in := false
	d := xml.NewDecoder(io.LimitReader(rc, 80<<20))
	for {
		t, err := d.Token()
		if err != nil {
			return out
		}
		switch e := t.(type) {
		case xml.StartElement:
			in = e.Name.Local == "t"
			if e.Name.Local == "tab" {
				sb.WriteByte('\t')
			}
		case xml.EndElement:
			in = false
			if e.Name.Local == wrap {
				out = append(out, sb.String())
				sb.Reset()
			}
		case xml.CharData:
			if in {
				sb.Write(e)
			}
		}
	}
}

func sheetText(f *zip.File, shared []string) string {
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	var sb strings.Builder
	d := xml.NewDecoder(io.LimitReader(rc, 80<<20))
	typ, ref, val := "", "", ""
	var row []string
	in := false
	for {
		t, err := d.Token()
		if err != nil || sb.Len() > 2<<20 {
			return sb.String()
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "c":
				typ, ref, val = "", "", ""
				for _, a := range e.Attr {
					if a.Name.Local == "t" {
						typ = a.Value
					}
					if a.Name.Local == "r" {
						ref = a.Value
					}
				}
			case "v", "t":
				in = true
			}
		case xml.CharData:
			if in {
				val += string(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v", "t":
				in = false
			case "c":
				if i, err := strconv.Atoi(val); typ == "s" && err == nil && i < len(shared) {
					val = shared[i]
				}
				if val != "" {
					row = append(row, ref+"="+val)
				}
			case "row":
				if len(row) > 0 {
					sb.WriteString(strings.Join(row, " | ") + "\n")
				}
				row = nil
			}
		}
	}
}

// siteIcon fetches the little picture of a site a bot linked to. The window keeps it for a week, misses included.
// A window only has six requests open at once, so an icon that's slow to come must not hold one of them for long: it's fetched
// next to it and is there the next time. A site without one isn't asked again for a while.
type favicon struct {
	done chan struct{}
	at   time.Time
	b    []byte // set before done closes
}

var (
	iconMu   sync.Mutex
	icons    = map[string]*favicon{}
	iconWait = time.Second
)

func siteIcon(w http.ResponseWriter, q *http.Request) {
	host := q.FormValue("d")
	if !hostName.MatchString(host) {
		http.NotFound(w, q)
		return
	}
	iconMu.Lock()
	i := icons[host]
	if i == nil || time.Since(i.at) > 10*time.Minute {
		if len(icons) >= 100 {
			clear(icons)
		}
		i = &favicon{done: make(chan struct{}), at: time.Now()}
		icons[host] = i
		go func() {
			defer close(i.done)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if b, _, err := getPublic(ctx, "https://"+host+"/favicon.ico", 200<<10); err == nil && strings.HasPrefix(http.DetectContentType(b), "image/") {
				i.b = b
			}
		}()
	}
	iconMu.Unlock()
	select {
	case <-i.done:
	case <-time.After(iconWait):
		http.NotFound(w, q)
		return
	}
	if i.b == nil {
		http.NotFound(w, q)
		return
	}
	w.Header().Set("Cache-Control", "max-age=604800")
	w.Header().Set("Content-Type", http.DetectContentType(i.b))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(i.b)
}

var hostName = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
