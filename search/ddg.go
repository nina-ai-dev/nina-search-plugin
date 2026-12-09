package search

import (
	"errors"
	"strconv"
	"strings"
)

// DDG is DuckDuckGo's page without JavaScript (html.duckduckgo.com), its form sent as a browser sends it. It often
// answers a program with its bot check instead (HTTP 202, or a page with its challenge form): said, never retried.
type DDG struct {
	Region string // its kl: "wt-wt" (no region) by default
}

func (d *DDG) Name() string { return "duckduckgo" }

// ErrBotCheck: DuckDuckGo asked to prove a person is there.
var ErrBotCheck = errors.New("its bot check (not a person)")

func (d *DDG) Search(h Host, query string, o Options, buf []byte) ([]Result, error) {
	kl := d.Region
	if kl == "" {
		kl = "wt-wt"
	}
	form := "q=" + queryEscape(query) + "&b=&kl=" + queryEscape(kl)
	if o.Safe {
		form += "&kp=1"
	} else {
		form += "&kp=-2"
	}
	req := "POST https://html.duckduckgo.com/html/\nUser-Agent: " + browserUA +
		"\nAccept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8\nAccept-Language: en-US,en;q=0.5" +
		"\nContent-Type: application/x-www-form-urlencoded\nOrigin: https://html.duckduckgo.com\nReferer: https://html.duckduckgo.com/" +
		"\nSec-Fetch-Dest: document\nSec-Fetch-Mode: navigate\nSec-Fetch-Site: same-origin\nSec-Fetch-User: ?1\n\n" + form
	st, n, err := h.HTTP([]byte(req), buf)
	if err != nil {
		return nil, err
	}
	page := string(buf[:n])
	if st == 202 || strings.Contains(page, `id="challenge-form"`) {
		return nil, ErrBotCheck
	}
	if st != 200 {
		return nil, errors.New("HTTP " + strconv.Itoa(st))
	}
	return parseDDG(page), nil
}

// parseDDG: its web results (each a div of class "web-result"; its ads are "result--ad", left out): the link of its
// h2 (DuckDuckGo's redirect: the page's address in its uddg), the title, the snippet.
func parseDDG(page string) []Result {
	var out []Result
	at := 0
	for {
		i := strings.Index(page[at:], `class="result results_links`)
		if i < 0 {
			break
		}
		i += at
		end := strings.Index(page[i+1:], `class="result results_links`)
		if end < 0 {
			end = len(page)
		} else {
			end += i + 1
		}
		block := page[i:end]
		at = end
		if !strings.Contains(block[:min(len(block), 200)], "web-result") || strings.Contains(block[:min(len(block), 200)], "result--ad") {
			continue
		}
		href, _ := between(block, `class="result__a" href="`, `"`, 0)
		title, _ := between(block, `class="result__a"`, `</a>`, 0)
		if k := strings.IndexByte(title, '>'); k >= 0 {
			title = title[k+1:]
		}
		snippet, _ := between(block, `class="result__snippet"`, `</a>`, 0)
		if k := strings.IndexByte(snippet, '>'); k >= 0 {
			snippet = snippet[k+1:]
		}
		u := ddgTarget(unescapeHTML(href))
		if u == "" {
			continue
		}
		out = append(out, Result{URL: u, Title: plainText(title), Content: plainText(snippet)})
	}
	return out
}

// ddgTarget: the page's address from DuckDuckGo's redirect (//duckduckgo.com/l/?uddg=…&rut=…), or the link itself.
func ddgTarget(href string) string {
	if i := strings.Index(href, "uddg="); i >= 0 {
		v := href[i+5:]
		if j := strings.IndexByte(v, '&'); j >= 0 {
			v = v[:j]
		}
		return unescapeURL(v)
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		return href
	}
	return ""
}
