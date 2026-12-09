package search

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// AppendJSON writes the outcome as SearXNG's JSON answer has it (results: title, url, content, engines, score,
// publishedDate; unresponsive_engines: [name, why]), its first top results only (0: all), so that her web search
// reads it as it read SearXNG's.
func AppendJSON(b []byte, query string, o Outcome, top int) []byte {
	b = append(b, `{"query":`...)
	b = appendString(b, query)
	b = append(b, `,"number_of_results":`...)
	b = strconv.AppendInt(b, int64(len(o.Results)), 10)
	b = append(b, `,"results":[`...)
	for i, r := range o.Results {
		if top > 0 && i == top {
			break
		}
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"title":`...)
		b = appendString(b, r.Title)
		b = append(b, `,"url":`...)
		b = appendString(b, r.URL)
		b = append(b, `,"content":`...)
		b = appendString(b, r.Content)
		if r.Published != "" {
			b = append(b, `,"publishedDate":`...)
			b = appendString(b, r.Published)
		}
		b = append(b, `,"engines":[`...)
		for j, e := range r.Engines {
			if j > 0 {
				b = append(b, ',')
			}
			b = appendString(b, e)
		}
		b = append(b, `],"positions":[`...)
		for j, p := range r.Positions {
			if j > 0 {
				b = append(b, ',')
			}
			b = strconv.AppendInt(b, int64(p), 10)
		}
		b = append(b, `],"score":`...)
		b = strconv.AppendFloat(b, r.Score, 'f', 4, 64)
		b = append(b, '}')
	}
	b = append(b, `],"unresponsive_engines":[`...)
	for i, u := range o.Unanswered {
		if i > 0 {
			b = append(b, ',')
		}
		name, why, _ := strings.Cut(u, ": ")
		b = append(b, '[')
		b = appendString(b, name)
		b = append(b, ',')
		b = appendString(b, why)
		b = append(b, ']')
	}
	return append(b, "]}"...)
}

// appendString: s as a JSON string (invalid UTF-8 as U+FFFD).
func appendString(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch {
			case c == '"' || c == '\\':
				b = append(b, '\\', c)
			case c == '\n':
				b = append(b, '\\', 'n')
			case c == '\r':
				b = append(b, '\\', 'r')
			case c == '\t':
				b = append(b, '\\', 't')
			case c < 0x20 || c == '<' || c == '>' || c == '&':
				b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			default:
				b = append(b, c)
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b = append(b, `�`...)
		} else if r == ' ' || r == ' ' {
			b = append(b, `\u202`...)
			b = append(b, hex[r&15])
		} else {
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	return append(b, '"')
}
