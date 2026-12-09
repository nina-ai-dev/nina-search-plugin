//go:build !wasip1

package search

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// NativeHost is Nina's two facilities in plain Go, for the tests and the comparison with SearXNG
// (cmd/search-compare): her http (a client of hers: 30 s, redirects followed) and her json (a path's value).
// Never in the module (the !wasip1 build only).
type NativeHost struct{ Client *http.Client }

func (h NativeHost) HTTP(req, o []byte) (int, int, error) {
	head, body, _ := bytes.Cut(req, []byte("\n\n"))
	lines := strings.Split(string(head), "\n")
	method, url, ok := strings.Cut(lines[0], " ")
	if !ok {
		return 0, 0, errors.New("the request's first line is METHOD URL")
	}
	r, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		return 0, 0, err
	}
	for _, l := range lines[1:] {
		if k, v, ok := strings.Cut(l, ":"); ok {
			r.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := c.Do(r)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	n, err := io.ReadFull(resp.Body, o)
	if err == nil {
		if k, _ := resp.Body.Read(make([]byte, 1)); k > 0 {
			return 0, 0, errors.New("the answer is larger than its buffer (" + strconv.Itoa(len(o)) + " bytes)")
		}
	} else if err != io.ErrUnexpectedEOF && err != io.EOF {
		return 0, 0, err
	}
	return resp.StatusCode, n, nil
}

// JSON as Nina's json facility: a.b.3.c; a string unquoted, anything else as its JSON; path# the count of members.
func (NativeHost) JSON(doc []byte, path string, o []byte) (int, error) {
	count := strings.HasSuffix(path, "#")
	path = strings.TrimSuffix(path, "#")
	var v any
	d := json.NewDecoder(bytes.NewReader(doc))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return 0, err
	}
	if path != "" {
		for _, k := range strings.Split(path, ".") {
			switch x := v.(type) {
			case map[string]any:
				var ok bool
				if v, ok = x[k]; !ok {
					return 0, errors.New("missing: " + k)
				}
			case []any:
				i, err := strconv.Atoi(k)
				if err != nil || i < 0 || i >= len(x) {
					return 0, errors.New("missing: " + k)
				}
				v = x[i]
			default:
				return 0, errors.New("missing: " + k)
			}
		}
	}
	var out []byte
	switch x := v.(type) {
	case string:
		if count {
			return 0, errors.New("not an array or object")
		}
		out = []byte(x)
	case []any:
		if count {
			out = strconv.AppendInt(nil, int64(len(x)), 10)
		}
	case map[string]any:
		if count {
			out = strconv.AppendInt(nil, int64(len(x)), 10)
		}
	}
	if out == nil {
		if count {
			return 0, errors.New("not an array or object")
		}
		out, _ = json.Marshal(v)
	}
	if len(out) > len(o) {
		return 0, errors.New("needs " + strconv.Itoa(len(out)) + " bytes")
	}
	return copy(o, out), nil
}
