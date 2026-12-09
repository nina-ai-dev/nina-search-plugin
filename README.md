# nina-search-plugin

Nina's own web search, as a WebAssembly module in her process. It replaces the SearXNG server she used,
because Google gives no search API without billing. It works the same on a phone as on a Pi.

It does what SearXNG did for her:

- **asks two services:**
  - Google's programmable search box, the way a web page's search box asks it (with the box's own token, no key);
  - DuckDuckGo's HTML page;
- **merges duplicates:** a page both services found becomes one result. The address is compared without its scheme. The result keeps the longer text and title, and https over http;
- **scores:** a result's score is the sum of 1/place over the places it was found, times the number of services that found it;
- **groups (the "classifier"):** results with a picture are kept together, up to 8 more within 20 places, as a page of results shows them;
- **answers in SearXNG's JSON:** `query`, `results` (title, url, content, engines, positions, score), and `unresponsive_engines`.

nina-live's `web_search` asks it first (`provides: search`, tool `nina_web_search`). If it fails, she asks a SearXNG server if one is set, then Gemini's grounding.

No SearXNG code is used. Its behaviour was read and compared, not translated (see NOTICE).

## Settings

Settings go in the plugin's config (her Settings, `plugin_config`). Every key is optional:

| key | default | |
|---|---|---|
| `engines` | `google cse, duckduckgo` | the services asked |
| `lang` | `en` | the results' language |
| `safe` | `false` | safe search |
| `cx` | a public site's box | another programmable search engine's id |

## Build and test

```sh
go test ./...                                   # parsers on invented fixtures, merging/ranking/grouping replayed
                                                # from SearXNG's own answers, the module in Nina's host (wasmplug)
NINA_SEARCH_LIVE=1 go test ./moduletest -run TestTheRealServices -v    # the real services, from her host
go run ./cmd/search-compare                     # against a running SearXNG (http://127.0.0.1:8888): how many of its
                                                # first ten are in ours
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o nina-search.wasm ./cmd/nina-search
tinygo build -target=wasip1 -buildmode=c-shared -no-debug -opt=z -o nina-search.wasm ./cmd/nina-search   # the release
```

Compared with Pascal's SearXNG on 10 invented queries, where the same services answered both (2026-12-09):

- of SearXNG's first 100 results, 68 were in our first ten and 83 anywhere in ours;
- with the same input lists, the order is SearXNG's exactly (`TestTheSameOrderAsSearXNG`);
- the difference comes from Google's box: it answers a little differently on each call. Asked twice, our own engine's first ten differ by about four.

DuckDuckGo often shows bots its check page. When it does, the answer says so in `unresponsive_engines`, and Google's results are kept.

## Licence

Anti-Capitalist Software License v1.4 (LICENSE).
