package search

import (
	"errors"
	"strconv"
	"strings"
)

// CSE is Google's Programmable Search, as its search box on a web page asks it (no key: the box's own token, read
// from its script and kept for an hour). The engine's id is the site's whose box it is (CX); Nina's settings may name
// another.
type CSE struct {
	CX  string       // the programmable search engine's id
	Now func() int64 // seconds (the token's hour)

	tok, lib, exp string
	until         int64
}

// DefaultCX: a public site's search box (the one SearXNG's google cse engine asks too).
const DefaultCX = "partner-pub-8993703457585266:4862972284"

// UserAgent: who asks, said plainly to every service (never a browser's name: a service's check on programs is
// its own to make; nina-controller and the maintainer, 2026-12-09)
var UserAgent = "Nina/0.1.0 (+https://github.com/nina-ai-dev)"

func (c *CSE) Name() string { return "google cse" }

func (c *CSE) cx() string {
	if c.CX != "" {
		return c.CX
	}
	return DefaultCX
}

// token: the box's token, from its script (cse.js), kept for an hour.
func (c *CSE) token(h Host, buf []byte) error {
	now := int64(0)
	if c.Now != nil {
		now = c.Now()
	}
	if c.tok != "" && now < c.until {
		return nil
	}
	st, n, err := h.HTTP([]byte("GET https://cse.google.com/cse/cse.js?cx="+queryEscape(c.cx())+"\nUser-Agent: "+UserAgent+"\n\n"), buf)
	if err != nil {
		return err
	}
	if st != 200 {
		return errors.New("its script: HTTP " + strconv.Itoa(st))
	}
	js := string(buf[:n])
	tok, _ := between(js, `"cse_token": "`, `"`, 0)
	if tok == "" {
		return errors.New("its script has no token")
	}
	lib, _ := between(js, `"cselibVersion": "`, `"`, 0)
	exp := ""
	if e, _ := between(js, `"exp": [`, `]`, 0); e != "" {
		exp = strings.NewReplacer(`"`, "", " ", "").Replace(e)
	}
	c.tok, c.lib, c.exp, c.until = tok, lib, exp, now+3600
	return nil
}

func (c *CSE) Search(h Host, query string, o Options, buf []byte) ([]Result, error) {
	if err := c.token(h, buf); err != nil {
		return nil, err
	}
	lang, safe := o.Lang, "off"
	if lang == "" {
		lang = "en"
	}
	if o.Safe {
		safe = "medium"
	}
	u := "https://cse.google.com/cse/element/v1?rsz=filtered_cse&num=20&hl=" + queryEscape(lang) + "&cselibv=" + c.lib +
		"&cx=" + queryEscape(c.cx()) + "&q=" + queryEscape(query) + "&safe=" + safe + "&cse_tok=" + queryEscape(c.tok) +
		"&callback=_&rurl=&searchtype="
	if c.exp != "" {
		u += "&exp=" + queryEscape(c.exp)
	}
	st, n, err := h.HTTP([]byte("GET "+u+"\nUser-Agent: "+UserAgent+"\nAccept: */*\nReferer: https://cse.google.com/\n\n"), buf)
	if err != nil {
		return nil, err
	}
	if st != 200 {
		c.tok = "" // a new token next time
		return nil, errors.New("HTTP " + strconv.Itoa(st))
	}
	body := buf[:n]
	a, b := indexByte(body, '{'), lastIndexByte(body, '}')
	if a < 0 || b < a {
		return nil, errors.New("not its answer")
	}
	doc := body[a : b+1]
	val := make([]byte, 4<<10)
	get := func(path string) string {
		k, err := h.JSON(doc, path, val)
		if err != nil {
			return ""
		}
		return string(val[:k])
	}
	if msg := get("error.message"); msg != "" {
		c.tok = ""
		return nil, errors.New(msg)
	}
	count, _ := strconv.Atoi(get("results#"))
	out := make([]Result, 0, count)
	for i := 0; i < count; i++ {
		p := "results." + strconv.Itoa(i) + "."
		url := get(p + "unescapedUrl")
		if url == "" {
			continue
		}
		out = append(out, Result{URL: url, Title: strings.TrimSpace(get(p + "titleNoFormatting")),
			Content: strings.Join(strings.Fields(get(p+"contentNoFormatting")), " "), Thumbnail: get(p + "richSnippet.cseThumbnail.src")})
	}
	return out, nil
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

func lastIndexByte(b []byte, c byte) int {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == c {
			return i
		}
	}
	return -1
}
