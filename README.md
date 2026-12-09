# nina-search-plugin

Nina's own web search, as a WebAssembly module in her process: no search server to run, no key, the same on a phone
as on a Pi. It replaces the SearXNG server she used, because Google gives no search API without billing. It is not
affiliated with or endorsed by the SearXNG project.

It does what that server did for her:

- **asks Google's programmable search box**, the way a web page's search box asks it (with the box's own token, no key);
- **merges duplicates:** the same page found twice becomes one result. The address is compared without its scheme. The result keeps the longer text and title, and https over http;
- **scores:** a result's score is the sum of 1/place over the places it was found, times the number of services that found it;
- **groups (the "classifier"):** results with a picture are kept together, up to 8 more within 20 places, as a page of results shows them;
- **answers in SearXNG's JSON:** `query`, `results` (title, url, content, engines, positions, score), and `unresponsive_engines`.

nina-live's `web_search` asks it first (`provides: search`, tool `nina_web_search`). If it fails, she asks a SearXNG server if one is set, then Gemini's grounding.

It is written in Go, with no SearXNG file copied. But its merging, scoring and grouping follow SearXNG's own source (`searx/results.py`), and its Google request follows SearXNG's `google_cse` engine. So it carries SearXNG's licence, AGPL-3.0 (see NOTICE).

## Settings

Settings go in the plugin's config (her Settings, `plugin_config`). Every key is optional:

| key | default | |
|---|---|---|
| `engines` | `google cse` | the services asked (Google's box is the only one) |
| `lang` | `en` | the results' language |
| `safe` | `false` | safe search |
| `cx` | a public site's box | another programmable search engine's id |

## Build and test

```sh
go test ./...                                   # parsers on invented fixtures, merging/ranking/grouping replayed
                                                # from SearXNG's own answers, the module in Nina's host (wasmplug)
NINA_SEARCH_LIVE=1 go test ./moduletest -run TestTheRealServices -v    # the real services, from her host
go run ./cmd/search-compare                     # against a running SearXNG (http://127.0.0.1:8888): how many of its
                                                # first ten are in ours; -each: each service alone
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o nina-search.wasm ./cmd/nina-search
tinygo build -target=wasip1 -buildmode=c-shared -no-debug -opt=z -o nina-search.wasm ./cmd/nina-search   # the release
```

Compared with Pascal's SearXNG on 10 invented queries, where the same services answered both (2026-12-09):

- of SearXNG's first 100 results, 68 were in our first ten and 83 anywhere in ours;
- with the same input lists, the order is SearXNG's exactly (`TestTheSameOrderAsSearXNG`);
- the difference comes from Google's box: it answers a little differently on each call. Asked twice, our own engine's first ten differ by about four.

It asks under its own name (User-Agent `Nina/0.1.0 (+https://github.com/nina-ai-dev)`), never a browser's. Asked so, on the same 10 queries (2026-12-09, `go run ./cmd/search-compare -each`):

- Google's box answered all 10, with 20 results each;
- DuckDuckGo refused all 10 with its check on programs, so it was dropped.

## Licence

GNU Affero General Public License v3.0 (LICENSE), as SearXNG's. Not affiliated with the SearXNG project.
