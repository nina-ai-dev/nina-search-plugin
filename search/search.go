// Package search is Nina's web search without a search API of her own (Google gives none without billing): it asks
// several public search services as a browser's page would, merges the same page found by several into one result,
// and ranks them (more services and higher places first). What SearXNG did for her, in a module of her own: no
// server to run, the same on a phone. Small: no fmt, no encoding/json, no net/http (Nina's facilities, Host).
package search

import (
	"errors"
	"sort"
	"strings"
)

// Host is what the search needs of Nina: an HTTP request and a value read from a JSON document (her facilities
// http and json, nina-live wasmplug/ABI.md).
type Host interface {
	// HTTP: req is "METHOD URL\n" + "Header: value\n"… + "\n" + body; the answer's body into o: its status and length
	HTTP(req, o []byte) (status, n int, err error)
	// JSON: the value at path (a.b.3.c; a string unquoted, anything else as its JSON; path# a count) into o
	JSON(doc []byte, path string, o []byte) (int, error)
}

// Result is one page found: by which services, at which places.
type Result struct {
	URL, Title, Content string
	Published           string   // as the service gave it ("" none)
	Thumbnail           string   // a picture of the page the service gave ("" none): its kind for the grouping
	Engines             []string // the services that found it, in the order they did
	Positions           []int    // its place in each one's list (from 1)
	Score               float64
}

// Engine is one search service.
type Engine interface {
	Name() string
	// Search: its results for the query, in its order; buf is a scratch buffer for its answers
	Search(h Host, query string, o Options, buf []byte) ([]Result, error)
}

// Options are the person's choices for a search.
type Options struct {
	Lang string // the results' interface language, "en" by default
	Safe bool   // safe search
}

// Outcome is a search's merged results and the services that did not answer.
type Outcome struct {
	Results    []Result
	Unanswered []string // "name: why"
}

// ErrNothing: no service gave a result.
var ErrNothing = errors.New("no results")

// Search asks each engine in turn and merges what they found. A service that fails is said in Unanswered; the
// search fails only when none gave anything.
func Search(h Host, engines []Engine, query string, o Options, buf []byte) (Outcome, error) {
	var out Outcome
	query = strings.TrimSpace(query)
	if query == "" {
		return out, errors.New("an empty query")
	}
	m := merger{byKey: map[string]int{}}
	for _, e := range engines {
		rs, err := e.Search(h, query, o, buf)
		if err != nil {
			out.Unanswered = append(out.Unanswered, e.Name()+": "+err.Error())
			continue
		}
		for i, r := range rs {
			m.add(e.Name(), i+1, r)
		}
	}
	out.Results = m.ranked()
	if len(out.Results) == 0 {
		return out, ErrNothing
	}
	return out, nil
}

// merger keeps one result per page: the same page is the same address but for its scheme (http or https), as
// SearXNG has it: its host, path, query and fragment as written.
type merger struct {
	list  []Result
	byKey map[string]int
}

func (m *merger) add(engine string, pos int, r Result) {
	if r.URL == "" {
		return
	}
	k := pageKey(r.URL)
	i, ok := m.byKey[k]
	if !ok {
		r.Engines, r.Positions = []string{engine}, []int{pos}
		m.byKey[k] = len(m.list)
		m.list = append(m.list, r)
		return
	}
	have := &m.list[i]
	have.Positions = append(have.Positions, pos)
	if !contains(have.Engines, engine) {
		have.Engines = append(have.Engines, engine)
	}
	if len(r.Content) > len(have.Content) { // the fuller description
		have.Content = r.Content
	}
	if len(r.Title) > len(have.Title) { // the fuller title
		have.Title = r.Title
	}
	if have.Thumbnail == "" {
		have.Thumbnail = r.Thumbnail
	}
	if have.Published == "" {
		have.Published = r.Published
	}
	if strings.HasPrefix(r.URL, "https://") && strings.HasPrefix(have.URL, "http://") {
		have.URL = r.URL
	}
}

// ranked: each result's score is the sum, over its places, of 1/place, times the number of places (a page several
// services found high comes first); ties keep the order found. Then the results of a kind are kept together (group).
func (m *merger) ranked() []Result {
	for i := range m.list {
		r := &m.list[i]
		s := 0.0
		for _, p := range r.Positions {
			s += 1 / float64(p)
		}
		r.Score = s * float64(len(r.Positions))
	}
	sort.SliceStable(m.list, func(a, b int) bool { return m.list[a].Score > m.list[b].Score })
	return group(m.list, kind)
}

// kind: a result's kind on a page of results: with a picture or without (every result here is a web page).
func kind(r *Result) string {
	if r.Thumbnail != "" {
		return "web:picture"
	}
	return "web"
}

// Grouping, as a page of results shows them: a result whose kind was seen within the last groupDistance places is
// put right after the others of its kind, up to groupMore more of them; else it starts its own group where it is.
const (
	groupMore     = 8
	groupDistance = 20
)

func group(rs []Result, kindOf func(*Result) string) []Result {
	type at struct{ index, left int }
	out := make([]Result, 0, len(rs))
	groups := map[string]*at{}
	for i := range rs {
		k := kindOf(&rs[i])
		g := groups[k]
		if g == nil || g.left <= 0 || len(out)-g.index >= groupDistance {
			out = append(out, rs[i])
			groups[k] = &at{index: len(out), left: groupMore}
			continue
		}
		idx := g.index
		out = append(out, Result{})
		copy(out[idx+1:], out[idx:])
		out[idx] = rs[i]
		for _, o := range groups {
			if o.index >= idx {
				o.index++
			}
		}
		g.left--
	}
	return out
}

func pageKey(u string) string {
	if i := strings.Index(u, "://"); i >= 0 {
		return u[i+3:]
	}
	return u
}

func contains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}
