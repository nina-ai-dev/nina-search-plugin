package search

import (
	"strconv"
	"strings"
)

// The few text tools a search needs, without net/url, html or fmt (they would bring fmt into the module).

// queryEscape: a form value, as a browser sends it (spaces as +).
func queryEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// unescapeURL: %XX and + decoded (a bad escape kept as it is).
func unescapeURL(s string) string {
	if !strings.ContainsAny(s, "%+") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '+' {
			b.WriteByte(' ')
			continue
		}
		if c == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

var entities = map[string]string{"amp": "&", "lt": "<", "gt": ">", "quot": `"`, "apos": "'", "nbsp": " ", "#39": "'",
	"#x27": "'", "hellip": "…", "mdash": "—", "ndash": "–", "rsquo": "’", "lsquo": "‘", "rdquo": "”", "ldquo": "“"}

// unescapeHTML: the common named entities and every numeric one.
func unescapeHTML(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '&')
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		s = s[i:]
		j := strings.IndexByte(s, ';')
		if j < 2 || j > 10 {
			b.WriteByte('&')
			s = s[1:]
			continue
		}
		name := s[1:j]
		if v, ok := entities[name]; ok {
			b.WriteString(v)
		} else if r, ok := numericEntity(name); ok {
			b.WriteRune(r)
		} else {
			b.WriteString(s[:j+1])
		}
		s = s[j+1:]
	}
}

func numericEntity(name string) (rune, bool) {
	if len(name) < 2 || name[0] != '#' {
		return 0, false
	}
	base, digits := 10, name[1:]
	if digits[0] == 'x' || digits[0] == 'X' {
		base, digits = 16, digits[1:]
	}
	v, err := strconv.ParseUint(digits, base, 32)
	if err != nil || v == 0 || v > 0x10FFFF {
		return 0, false
	}
	return rune(v), true
}

// plainText: an HTML fragment's text as a page reads: its tags gone (a block's, a space; an inline one's, nothing),
// its entities decoded, its spaces one.
func plainText(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		j := strings.IndexByte(s[i:], '>')
		if j < 0 {
			break
		}
		if block(s[i+1 : i+j]) {
			b.WriteByte(' ')
		}
		s = s[i+j+1:]
	}
	return strings.Join(strings.Fields(unescapeHTML(b.String())), " ")
}

// block: a tag that breaks the line (br, p, div, li, td, a heading)
func block(tag string) bool {
	tag = strings.TrimPrefix(strings.ToLower(tag), "/")
	if i := strings.IndexAny(tag, " /\t\n"); i >= 0 {
		tag = tag[:i]
	}
	switch tag {
	case "br", "p", "div", "li", "ul", "ol", "td", "tr", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

// between: the text after the first `from` (at or after start) up to the next `to`, and where that ends; -1 none.
func between(s, from, to string, start int) (string, int) {
	i := strings.Index(s[start:], from)
	if i < 0 {
		return "", -1
	}
	i += start + len(from)
	j := strings.Index(s[i:], to)
	if j < 0 {
		return "", -1
	}
	return s[i : i+j], i + j + len(to)
}
