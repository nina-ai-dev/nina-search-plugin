package search

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"testing"
)

// SearXNG's answers (testdata/searxng-order.json: Pascal's SearXNG, 2026-12-09, invented queries): each result with
// the services that found it and its places in their lists. The same lists given to this search come out in
// SearXNG's order: its merging, its scores and its grouping of results with a picture.
func TestTheSameOrderAsSearXNG(t *testing.T) {
	b, err := os.ReadFile("testdata/searxng-order.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Query   string
		Results []struct {
			URL, Title string
			Engines    []string
			Positions  []int
			Thumbnail  bool
		}
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		// each service's own list, in its order, as it answered
		lists := map[string][]Result{}
		type placed struct {
			pos int
			r   Result
		}
		per := map[string][]placed{}
		for _, r := range c.Results {
			th := ""
			if r.Thumbnail {
				th = "x"
			}
			for i, e := range r.Engines {
				per[e] = append(per[e], placed{r.Positions[i], Result{URL: r.URL, Title: r.Title, Thumbnail: th}})
			}
		}
		var engines []Engine
		for e, ps := range per {
			sort.Slice(ps, func(a, b int) bool { return ps[a].pos < ps[b].pos })
			for _, p := range ps {
				lists[e] = append(lists[e], p.r)
			}
			engines = append(engines, fixed{e, lists[e], nil})
		}
		sort.Slice(engines, func(a, b int) bool { return engines[a].Name() < engines[b].Name() })
		got, err := Search(nil, engines, c.Query, Options{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var want, have []string
		for _, r := range c.Results {
			want = append(want, r.URL)
		}
		for _, r := range got.Results {
			have = append(have, r.URL)
		}
		if strings.Join(have, "\n") != strings.Join(want, "\n") {
			t.Errorf("%q: the order\n got  %v\n want %v", c.Query, have, want)
		}
	}
}

// Two services, the same pages: one result each, found by both, its places kept; the fuller text and title, https
// over http; ranked by places (×2 for two); then grouped by kind (Two pulled up beside One, Four beside Three).
// Worked by hand. CONTROL: www. or a trailing slash is another page, as for SearXNG.
func TestTwoServicesMerged(t *testing.T) {
	a := fixed{"a", []Result{
		{URL: "http://example.org/one", Title: "One", Content: "short"},
		{URL: "https://example.org/two", Title: "Two"},
		{URL: "https://example.org/three", Title: "Three", Thumbnail: "p"},
		{URL: "https://www.example.org/three/", Title: "Another three"},
	}, nil}
	b := fixed{"b", []Result{
		{URL: "https://example.org/three", Title: "Three, in full", Content: "three's longer text"},
		{URL: "https://example.org/one", Title: "One", Content: "a longer description"},
		{URL: "https://example.org/four", Title: "Four", Thumbnail: "p"},
	}, nil}
	got, err := Search(nil, []Engine{a, b}, "q", Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// by score: one (1/1 + 1/2) × 2 = 3; three (1/3 + 1/1) × 2 = 2.67; two 1/2; four 1/3; another three 1/4
	var order []string
	for _, r := range got.Results {
		order = append(order, r.Title)
	}
	if strings.Join(order, "|") != "One|Two|Another three|Three, in full|Four" {
		t.Fatalf("order: %v", order)
	}
	one := got.Results[0]
	if one.URL != "https://example.org/one" || one.Content != "a longer description" || strings.Join(one.Engines, ",") != "a,b" ||
		len(one.Positions) != 2 || one.Score != 3 {
		t.Errorf("one: %+v", one)
	}
	// CONTROL: a service that fails is said, the others' results kept; none at all: no results
	bad := fixed{"bad", nil, errors.New("HTTP 503")}
	got, err = Search(nil, []Engine{bad, a}, "q", Options{}, nil)
	if err != nil || len(got.Results) != 4 || len(got.Unanswered) != 1 || got.Unanswered[0] != "bad: HTTP 503" {
		t.Errorf("a service failing: %v %+v", err, got)
	}
	if _, err := Search(nil, []Engine{bad}, "q", Options{}, nil); !errors.Is(err, ErrNothing) {
		t.Errorf("CONTROL: no service answered: %v", err)
	}
}

func TestGroupingAsAPageOfResults(t *testing.T) {
	// pictures at 1, 4, 5: grouped after the first; plain ones keep their order
	in := []Result{{URL: "p1", Thumbnail: "x"}, {URL: "a"}, {URL: "b"}, {URL: "p2", Thumbnail: "x"}, {URL: "p3", Thumbnail: "x"}, {URL: "c"}}
	var got []string
	for _, r := range group(in, kind) {
		got = append(got, r.URL)
	}
	if strings.Join(got, " ") != "p1 p2 p3 a b c" {
		t.Errorf("grouped: %v", got)
	}
}

type fixed struct {
	name string
	rs   []Result
	err  error
}

func (f fixed) Name() string { return f.name }
func (f fixed) Search(Host, string, Options, []byte) ([]Result, error) {
	return append([]Result(nil), f.rs...), f.err
}
