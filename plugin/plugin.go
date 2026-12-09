// Package plugin is Nina's search plugin: her web search's own engine (nina-live websearch tries it first, through its
// tool nina_web_search), in place of a SearXNG server. Its settings: which services to ask, the results' language,
// safe search, another programmable search engine's id.
package plugin

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-search-plugin/search"
)

// Host is Nina's facilities as the plugin uses them.
type Host interface {
	search.Host
	ConfigGet(o []byte) (int, error)
	Log(line string)
	Now() time.Time
}

// Settings as saved (config_get: a JSON object, every key optional).
type Settings struct {
	Engines []string // "google cse" (default), "duckduckgo" (its bot check refuses Nina's honest User-Agent, 2026-12-09)
	Lang    string   // "en"
	Safe    bool
	CX      string // another programmable search engine's id
}

type Plugin struct {
	H Host

	set     Settings
	engines []search.Engine
	buf     []byte // its answers' scratch: made once (a search's page is at most a few hundred KB)
	out     []byte
}

const maxAnswer = 512 << 10

// Start reads its settings.
func (p *Plugin) Start() error {
	p.buf = make([]byte, maxAnswer)
	return p.load()
}

func (p *Plugin) load() error {
	p.set = Settings{Engines: []string{"google cse"}, Lang: "en"}
	n, err := p.H.ConfigGet(p.buf)
	if err == nil && n > 0 {
		doc := append([]byte(nil), p.buf[:n]...)
		val := make([]byte, 1<<10)
		get := func(path string) (string, bool) {
			k, err := p.H.JSON(doc, path, val)
			if err != nil {
				return "", false
			}
			return string(val[:k]), true
		}
		if v, ok := get("engines"); ok && strings.TrimSpace(v) != "" {
			p.set.Engines = nil
			for _, e := range strings.Split(v, ",") {
				if e = strings.TrimSpace(e); e != "" {
					p.set.Engines = append(p.set.Engines, e)
				}
			}
		}
		if v, ok := get("lang"); ok && v != "" {
			p.set.Lang = v
		}
		if v, ok := get("safe"); ok {
			p.set.Safe = v == "true" || v == "on" || v == "yes"
		}
		if v, ok := get("cx"); ok {
			p.set.CX = strings.TrimSpace(v)
		}
	}
	p.engines = nil
	for _, e := range p.set.Engines {
		switch e {
		case "google cse":
			p.engines = append(p.engines, &search.CSE{CX: p.set.CX, Now: func() int64 { return p.H.Now().Unix() }})
		case "duckduckgo":
			p.engines = append(p.engines, &search.DDG{})
		default:
			return errors.New("no search service called " + strconv.Quote(e) + " (google cse, duckduckgo)")
		}
	}
	if len(p.engines) == 0 {
		return errors.New("no search service on")
	}
	return nil
}

// Tick: nothing on a schedule.
func (p *Plugin) Tick(time.Time) {}

// Tool: nina_web_search {"query", "top"} → SearXNG's JSON answer (search.AppendJSON).
func (p *Plugin) Tool(name string, args []byte) (string, error) {
	if name != "nina_web_search" {
		return "", errors.New("no tool " + name)
	}
	val := make([]byte, 2<<10)
	k, err := p.H.JSON(args, "query", val)
	if err != nil || k == 0 {
		return "", errors.New("nina_web_search: {\"query\": \"…\"}")
	}
	query := string(val[:k])
	top := 10
	if k, err := p.H.JSON(args, "top", val); err == nil {
		if n, err := strconv.Atoi(string(val[:k])); err == nil && n > 0 {
			top = n
		}
	}
	o, err := search.Search(p.H, p.engines, query, search.Options{Lang: p.set.Lang, Safe: p.set.Safe}, p.buf)
	for _, u := range o.Unanswered {
		p.H.Log("search: " + u)
	}
	if err != nil {
		if len(o.Unanswered) > 0 {
			return "", errors.New(err.Error() + " (" + strings.Join(o.Unanswered, "; ") + ")")
		}
		return "", err
	}
	p.out = search.AppendJSON(p.out[:0], query, o, top)
	return string(p.out), nil
}

// UI: its card's calls: GET /settings (what is on).
func (p *Plugin) UI(method, path string, body []byte) (int, []byte) {
	if method == "GET" && path == "/settings" {
		b := []byte(`{"engines":"` + strings.Join(p.set.Engines, ", ") + `","lang":"` + p.set.Lang + `","safe":` + strconv.FormatBool(p.set.Safe) + `}`)
		return 200, b
	}
	return 404, []byte("no route " + path)
}
