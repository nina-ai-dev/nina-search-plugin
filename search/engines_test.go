package search

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// served answers a request by the start of its URL with a file of testdata (status 200, else the status given), and
// keeps every request; its JSON is Nina's json facility's (NativeHost).
type served struct {
	NativeHost
	files map[string]string // URL prefix → testdata file ("" with status: an empty answer)
	codes map[string]int
	reqs  *[]string
}

func (s served) HTTP(req, o []byte) (int, int, error) {
	*s.reqs = append(*s.reqs, string(req))
	line, _, _ := bytes.Cut(req, []byte("\n"))
	_, url, _ := strings.Cut(string(line), " ")
	for p, f := range s.files {
		if strings.HasPrefix(url, p) {
			code := 200
			if c, ok := s.codes[p]; ok {
				code = c
			}
			if f == "" {
				return code, 0, nil
			}
			b, err := os.ReadFile("testdata/" + f)
			if err != nil {
				return 0, 0, err
			}
			return code, copy(o, b), nil
		}
	}
	return 404, 0, nil
}

func TestCSE(t *testing.T) {
	var reqs []string
	h := served{files: map[string]string{"https://cse.google.com/cse/cse.js": "cse.js", "https://cse.google.com/cse/element/v1": "cse-element.js"}, reqs: &reqs}
	now := int64(1000)
	c := &CSE{CX: "partner-pub-0000000000000000:test", Now: func() int64 { return now }}
	buf := make([]byte, 64<<10)
	rs, err := c.Search(h, "heat pump & you", Options{}, buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].URL != "https://wiki.example.org/Heat_pump" || rs[0].Title != "Heat pump - Example Wiki" ||
		rs[0].Content != "A heat pump moves heat from a cold place to a warm one." || rs[0].Thumbnail != "https://img.example.org/t.jpg" ||
		rs[1].URL != "https://energy.example.gov/heat-pumps?x=1&y=2" || rs[1].Title != "Heat pumps & you" || rs[1].Thumbnail != "" {
		t.Fatalf("results: %+v", rs)
	}
	q := reqs[1]
	for _, want := range []string{"cx=partner-pub-0000000000000000%3Atest", "q=heat+pump+%26+you", "cse_tok=TOKEN-ONE", "cselibv=lib0123",
		"exp=cc%2Capo", "hl=en", "safe=off", "\nReferer: https://cse.google.com/", "\nUser-Agent: Mozilla/"} {
		if !strings.Contains(q, want) {
			t.Errorf("its request has no %q: %s", want, q)
		}
	}
	// the token kept for an hour, then read again
	c.Search(h, "again", Options{}, buf)
	now += 3601
	c.Search(h, "later", Options{}, buf)
	scripts := 0
	for _, r := range reqs {
		if strings.Contains(r, "/cse.js") {
			scripts++
		}
	}
	if scripts != 2 {
		t.Errorf("its script read %d times, want 2 (once, then after the hour)", scripts)
	}
	// CONTROL: its error said, its token dropped (a new one next time)
	h.files["https://cse.google.com/cse/element/v1"] = "cse-error.js"
	if _, err := c.Search(h, "q", Options{}, buf); err == nil || err.Error() != "Too many requests" || c.tok != "" {
		t.Errorf("an error answer: %v, token %q", err, c.tok)
	}
}

func TestDuckDuckGo(t *testing.T) {
	var reqs []string
	h := served{files: map[string]string{"https://html.duckduckgo.com/html/": "ddg.html"}, reqs: &reqs}
	rs, err := (&DDG{}).Search(h, "list comprehension", Options{}, make([]byte, 64<<10))
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("results (its advert left out): %+v", rs)
	}
	if rs[0].URL != "https://docs.example.org/lists/comprehension.html" || rs[0].Title != "Lists & comprehensions - Example Docs" ||
		rs[0].Content != "A list comprehension makes a new list from another's items, in one line." {
		t.Errorf("a direct link: %+v", rs[0])
	}
	if rs[1].URL != "https://blog.example.net/post?id=7&lang=en" || rs[1].Title != "A blog's post" || rs[1].Content != "Seven ways, each shown." {
		t.Errorf("its redirect: %+v", rs[1])
	}
	if r := reqs[0]; !strings.HasPrefix(r, "POST https://html.duckduckgo.com/html/\n") || !strings.HasSuffix(r, "\n\nq=list+comprehension&b=&kl=wt-wt&kp=-2") ||
		!strings.Contains(r, "\nContent-Type: application/x-www-form-urlencoded\n") {
		t.Errorf("its request: %q", r)
	}
	// CONTROL: its bot check, as a 202 or as its challenge page, is said
	h.codes = map[string]int{"https://html.duckduckgo.com/html/": 202}
	if _, err := (&DDG{}).Search(h, "q", Options{}, make([]byte, 64<<10)); err != ErrBotCheck {
		t.Errorf("a 202: %v", err)
	}
	h.codes = nil
	h.files["https://html.duckduckgo.com/html/"] = "ddg-challenge.html"
	if _, err := (&DDG{}).Search(h, "q", Options{}, make([]byte, 64<<10)); err != ErrBotCheck {
		t.Errorf("its challenge page: %v", err)
	}
}

func TestAnswerAsSearXNGs(t *testing.T) {
	o := Outcome{Results: []Result{{URL: "https://a.example/?x=1&y=<2>", Title: `"Quoted" \ title`, Content: "line\none ", Engines: []string{"google cse", "duckduckgo"},
		Positions: []int{1, 3}, Score: 2.6667}, {URL: "https://b.example", Title: "B"}}, Unanswered: []string{"duckduckgo: its bot check (not a person)"}}
	b := AppendJSON(nil, "q \"x\"", o, 1)
	h := NativeHost{}
	val := make([]byte, 256)
	get := func(p string) string {
		n, err := h.JSON(b, p, val)
		if err != nil {
			t.Fatalf("%s: %v in %s", p, err, b)
		}
		return string(val[:n])
	}
	if get("query") != `q "x"` || get("results#") != "1" || get("results.0.url") != "https://a.example/?x=1&y=<2>" ||
		get("results.0.title") != `"Quoted" \ title` || get("results.0.content") != "line\none " || get("results.0.engines.1") != "duckduckgo" ||
		get("results.0.score") != "2.6667" || get("unresponsive_engines.0.1") != "its bot check (not a person)" || get("number_of_results") != "2" {
		t.Errorf("its answer: %s", b)
	}
}

func TestText(t *testing.T) {
	if got := unescapeHTML("a &amp; b &lt;c&gt; &#x27;d&#39; &#8212; &bogus; & e"); got != "a & b <c> 'd' — &bogus; & e" {
		t.Errorf("unescapeHTML: %q", got)
	}
	if got := unescapeURL("a%20b+c%2Fd%zz"); got != "a b c/d%zz" {
		t.Errorf("unescapeURL: %q", got)
	}
	if got := queryEscape("ă b&c/~"); got != "%C4%83+b%26c%2F~" {
		t.Errorf("queryEscape: %q", got)
	}
	if got := plainText("<b>Py</b>thon &amp;  <i>z</i><br/>w<p class=a>v</p>"); got != "Python & z w v" {
		t.Errorf("plainText: %q", got)
	}
}
