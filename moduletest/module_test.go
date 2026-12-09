// The module in Nina's own module host (nina-live wasmplug), as she loads it: its tool called as her web search calls
// it, the services' answers served from the search package's invented testdata, its settings from its data folder.
// NINA_SEARCH_LIVE=1: the real services too (TestTheRealServices).
package moduletest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-live/wasmplug"
)

var wasm []byte

// TestMain builds the module with plain Go for wasip1 (NINA_TEST_WASM: a module built already, as CI's TinyGo one).
func TestMain(m *testing.M) {
	if f := os.Getenv("NINA_TEST_WASM"); f != "" {
		var err error
		if wasm, err = os.ReadFile(f); err != nil {
			panic(err)
		}
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "nsp-wasm")
	if err != nil {
		panic(err)
	}
	out := filepath.Join(dir, "nina-searxng.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", out, "../cmd/nina-searxng")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic("building the module: " + err.Error())
	}
	if wasm, err = os.ReadFile(out); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// services: the search services' answers from testdata, by the start of the URL; every request kept.
type services struct {
	files map[string]string
	code  map[string]int
	reqs  []string
}

func (s *services) RoundTrip(r *http.Request) (*http.Response, error) {
	s.reqs = append(s.reqs, r.Method+" "+r.URL.String())
	for p, f := range s.files {
		if strings.HasPrefix(r.URL.String(), p) {
			b, err := os.ReadFile(filepath.Join("..", "search", "testdata", f))
			if err != nil {
				return nil, err
			}
			code := 200
			if c, ok := s.code[p]; ok {
				code = c
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b)), Header: http.Header{}, Request: r}, nil
		}
	}
	return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: r}, nil
}

func load(t *testing.T, out http.RoundTripper, config string) (*wasmplug.Plugin, *bytes.Buffer) {
	t.Helper()
	data := t.TempDir()
	if config != "" {
		os.WriteFile(filepath.Join(data, "config"), []byte(config), 0o600)
	}
	var log bytes.Buffer
	p, err := wasmplug.Load(context.Background(), wasm, wasmplug.Config{Name: "searxng", Data: data, Out: out, Log: &log, Tick: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close(context.Background()) })
	return p, &log
}

type answer struct {
	Query   string `json:"query"`
	Results []struct {
		Title, URL, Content string
		Engines             []string
		Score               float64
	} `json:"results"`
	Unresponsive [][]string `json:"unresponsive_engines"`
}

func TestItsSearchInHerHost(t *testing.T) {
	s := &services{files: map[string]string{"https://cse.google.com/cse/cse.js": "cse.js", "https://cse.google.com/cse/element/v1": "cse-element.js"}}
	p, log := load(t, s, "")
	b, err := p.Tool(context.Background(), []byte("nina_web_search"), []byte(`{"query": "heat pump", "top": 1}`))
	if err != nil {
		t.Fatalf("%v (log: %s)", err, log)
	}
	var a answer
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	// Google's box gave two (the one with a picture first); one asked for
	if a.Query != "heat pump" || len(a.Results) != 1 || a.Results[0].URL != "https://wiki.example.org/Heat_pump" ||
		a.Results[0].Engines[0] != "google cse" || len(a.Unresponsive) != 0 {
		t.Errorf("its answer: %s", b)
	}
	for _, r := range s.reqs { // Google's box only
		if !strings.HasPrefix(r, "GET https://cse.google.com/") {
			t.Errorf("asked: %v", s.reqs)
		}
	}
	// its answer an error: said, in its log too
	s.files["https://cse.google.com/cse/element/v1"] = "cse-error.js"
	if _, err := p.Tool(context.Background(), []byte("nina_web_search"), []byte(`{"query": "heat pump"}`)); err == nil ||
		!strings.Contains(err.Error(), "Too many requests") || !strings.Contains(log.String(), "search: google cse: Too many requests") {
		t.Errorf("Google's box refusing: %v (log %s)", err, log)
	}
	// CONTROL: no query, no search
	if _, err := p.Tool(context.Background(), []byte("nina_web_search"), []byte(`{}`)); err == nil {
		t.Error("CONTROL: a search without a query")
	}
}

func TestItsSettings(t *testing.T) {
	s := &services{files: map[string]string{"https://cse.google.com/cse/cse.js": "cse.js", "https://cse.google.com/cse/element/v1": "cse-element.js"}}
	p, _ := load(t, s, `{"cx": "partner-pub-0000000000000000:mine", "safe": true, "lang": "ro"}`)
	if _, err := p.Tool(context.Background(), []byte("nina_web_search"), []byte(`{"query": "x"}`)); err != nil {
		t.Fatal(err)
	}
	for _, r := range s.reqs {
		if !strings.Contains(r, "cx=partner-pub-0000000000000000%3Amine") {
			t.Errorf("its own search box not asked: %v", s.reqs)
		}
	}
	if q := s.reqs[len(s.reqs)-1]; !strings.Contains(q, "safe=medium") || !strings.Contains(q, "hl=ro") {
		t.Errorf("safe search and the language not asked: %s", q)
	}
	if code, ui, err := p.UI(context.Background(), []byte("GET"), []byte("/settings"), nil); err != nil || code != 200 || string(ui) != `{"engines":"google cse","lang":"ro","safe":true}` {
		t.Errorf("its settings: %d %s %v", code, ui, err)
	}
	// CONTROL: a service it does not have refuses its start (DuckDuckGo was dropped)
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, "config"), []byte(`{"engines": "duckduckgo"}`), 0o600)
	if _, err := wasmplug.Load(context.Background(), wasm, wasmplug.Config{Name: "searxng", Data: data, Tick: -1}); err == nil ||
		!strings.Contains(err.Error(), `no search service called "duckduckgo"`) {
		t.Errorf("CONTROL: a service it does not have: %v", err)
	}
}

// The real services, from her host, as on a phone (NINA_SEARCH_LIVE=1; invented queries only).
func TestTheRealServices(t *testing.T) {
	if os.Getenv("NINA_SEARCH_LIVE") == "" {
		t.Skip("NINA_SEARCH_LIVE=1: the real services")
	}
	p, log := load(t, nil, "")
	for _, q := range []string{"what is a heat pump", "Danube river length"} {
		b, err := p.Tool(context.Background(), []byte("nina_web_search"), []byte(`{"query": "`+q+`", "top": 5}`))
		if err != nil {
			t.Fatalf("%q: %v (log %s)", q, err, log)
		}
		var a answer
		json.Unmarshal(b, &a)
		if len(a.Results) != 5 {
			t.Errorf("%q: %s", q, b)
		}
		t.Logf("%q: %d results, first %s (%v); unanswered %v", q, len(a.Results), a.Results[0].URL, a.Results[0].Engines, a.Unresponsive)
	}
}
