// search-compare: this search against a SearXNG (the original), query by query: how many of SearXNG's first results
// this one found too, in its first ones, and which services answered each. Invented queries only (a file, one a line,
// or the built-in list).
//
//	go run ./cmd/search-compare [-searxng http://127.0.0.1:8888] [-top 10] [-queries FILE] [-json]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nina-ai-dev/nina-search-plugin/search"
)

var builtin = []string{
	"weather timisoara tomorrow", "golang wasm http client", "home assistant release notes",
	"how long to boil an egg", "Bucharest population", "python list comprehension",
	"best time to plant tulips", "what is a heat pump", "Danube river length", "sourdough starter feeding ratio",
}

type sx struct {
	Results []struct {
		URL     string   `json:"url"`
		Engines []string `json:"engines"`
	} `json:"results"`
	Unresponsive [][]string `json:"unresponsive_engines"`
}

func main() {
	base := flag.String("searxng", "http://127.0.0.1:8888", "the SearXNG to compare with")
	top := flag.Int("top", 10, "the first results compared")
	qf := flag.String("queries", "", "a file of queries, one a line (default: the built-in invented ones)")
	asJSON := flag.Bool("json", false, "one JSON line per query")
	each := flag.Bool("each", false, "each service alone: how many results it gave, or what it answered instead (no SearXNG)")
	ua := flag.String("ua", search.UserAgent, "the User-Agent said to the services")
	flag.Parse()
	search.UserAgent = *ua
	qs := builtin
	if *qf != "" {
		f, err := os.Open(*qf)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		qs = nil
		for s := bufio.NewScanner(f); s.Scan(); {
			if q := strings.TrimSpace(s.Text()); q != "" {
				qs = append(qs, q)
			}
		}
	}
	h := search.NativeHost{}
	engines := []search.Engine{&search.CSE{Now: func() int64 { return time.Now().Unix() }}}
	buf := make([]byte, 512<<10)
	var sumOver, sumAny, sumTheirs int
	if *each {
		for _, e := range engines {
			got, failed := 0, map[string]int{}
			for _, q := range qs {
				rs, err := e.Search(h, q, search.Options{}, buf)
				if err != nil {
					failed[err.Error()]++
					fmt.Printf("%-12s %-36.36s %v\n", e.Name(), q, err)
					continue
				}
				got++
				fmt.Printf("%-12s %-36.36s %d results\n", e.Name(), q, len(rs))
				time.Sleep(time.Second)
			}
			fmt.Printf("%s: answered %d of %d (User-Agent %q); instead: %v\n\n", e.Name(), got, len(qs), search.UserAgent, failed)
		}
		return
	}
	for _, q := range qs {
		ours, err := search.Search(h, engines, q, search.Options{}, buf)
		var theirs sx
		resp, herr := http.Get(*base + "/search?format=json&q=" + url.QueryEscape(q))
		if herr == nil {
			json.NewDecoder(resp.Body).Decode(&theirs)
			resp.Body.Close()
		}
		mine, all := map[string]bool{}, map[string]bool{}
		for i, r := range ours.Results {
			if i < *top {
				mine[key(r.URL)] = true
			}
			all[key(r.URL)] = true
		}
		over, anywhere, n := 0, 0, 0
		for i, r := range theirs.Results {
			if i == *top {
				break
			}
			n++
			if mine[key(r.URL)] {
				over++
			}
			if all[key(r.URL)] {
				anywhere++
			}
		}
		// the same services answered both: a like-for-like comparison
		theirEngs := map[string]bool{}
		for _, r := range theirs.Results {
			for _, e := range r.Engines {
				theirEngs[e] = true
			}
		}
		same := true
		for _, e := range []string{"google cse", "duckduckgo"} { // SearXNG's too: like for like is Google's box alone
			had := false
			for _, r := range ours.Results {
				for _, x := range r.Engines {
					had = had || x == e
				}
			}
			same = same && had == theirEngs[e]
		}
		if same {
			sumOver, sumAny, sumTheirs = sumOver+over, sumAny+anywhere, sumTheirs+n
		}
		engs := map[string]int{}
		for _, r := range ours.Results {
			for _, e := range r.Engines {
				engs[e]++
			}
		}
		if *asJSON {
			b, _ := json.Marshal(map[string]any{"query": q, "ours": len(ours.Results), "theirs": len(theirs.Results), "overlap": over, "anywhere": anywhere, "same_engines": same,
				"of": n, "engines": engs, "unanswered": ours.Unanswered, "their_unresponsive": theirs.Unresponsive, "error": errString(err)})
			fmt.Println(string(b))
			continue
		}
		fmt.Printf("%-36.36s ours %2d theirs %2d  their top%d: in our top%d %2d, in ours %2d of %-2d  same engines %-5v %v %s\n",
			q, len(ours.Results), len(theirs.Results), *top, *top, over, anywhere, n, same, engs, errString(err))
	}
	if !*asJSON && sumTheirs > 0 {
		fmt.Printf("where the same services answered both: of SearXNG's first %d results, %d in our first %d (%.0f%%), %d anywhere in ours (%.0f%%)\n",
			sumTheirs, sumOver, *top, 100*float64(sumOver)/float64(sumTheirs), sumAny, 100*float64(sumAny)/float64(sumTheirs))
	}
}

func key(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	return strings.TrimPrefix(strings.ToLower(p.Host), "www.") + strings.TrimSuffix(p.Path, "/") + "?" + p.RawQuery
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
