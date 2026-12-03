package crawler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const (
	MaxRedirectEntries    = 100
	MaxRedirectInputBytes = 64 * 1024
)

type RedirectInput struct {
	URL   string
	Line  int
	Error string
}

// ParseRedirectInput parses a URL list for redirect checks, which are limited
// to MaxRedirectInputBytes and MaxRedirectEntries.
func ParseRedirectInput(raw string) ([]RedirectInput, error) {
	if len(raw) > MaxRedirectInputBytes {
		return nil, errors.New("redirect input exceeds 64 KB")
	}
	return parseURLList(raw, MaxRedirectEntries)
}

// ParseURLList parses a URL list of any size: one URL per line, a JSON array,
// or a copied quoted list.
func ParseURLList(raw string) ([]RedirectInput, error) {
	return parseURLList(raw, 0)
}

func parseURLList(raw string, maxEntries int) ([]RedirectInput, error) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	// Remove only matching list brackets, not brackets inside IPv6 URLs.
	if trimmed := strings.TrimSpace(raw); strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		first, last := strings.Index(raw, "["), strings.LastIndex(raw, "]")
		raw = raw[:first] + " " + raw[first+1:last] + " " + raw[last+1:]
	}

	var entries []RedirectInput
	add := func(value string, line int, parseErr error) {
		entry := RedirectInput{URL: value, Line: line}
		if parseErr == nil {
			parseErr = validateRedirectURL(value)
		}
		if parseErr != nil {
			entry.Error = fmt.Sprintf("Line %d: %v", line, parseErr)
		}
		entries = append(entries, entry)
	}
	for line, text := range strings.Split(raw, "\n") {
		text = strings.TrimSpace(text)
		for text != "" {
			text = strings.TrimLeftFunc(text, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
			if text == "" {
				break
			}
			if text[0] != '"' {
				add(strings.TrimSpace(strings.TrimSuffix(text, ",")), line+1, nil)
				break
			}
			end, escaped := -1, false
			for index := 1; index < len(text); index++ {
				if escaped {
					escaped = false
				} else if text[index] == '\\' {
					escaped = true
				} else if text[index] == '"' {
					end = index
					break
				}
			}
			if end < 0 {
				add(text, line+1, errors.New("invalid quoted entry"))
				break
			}
			rest := strings.TrimSpace(text[end+1:])
			if rest != "" && rest[0] != ',' {
				add(text, line+1, errors.New("expected a comma after the quoted URL"))
				break
			}
			var value string
			err := json.Unmarshal([]byte(text[:end+1]), &value)
			if err != nil {
				add(text[:end+1], line+1, errors.New("invalid JSON string"))
			} else {
				add(value, line+1, nil)
			}
			text = rest
		}
		if maxEntries > 0 && len(entries) > maxEntries {
			return nil, fmt.Errorf("enter at most %d redirect entries", maxEntries)
		}
	}
	valid := false
	for _, entry := range entries {
		valid = valid || entry.Error == ""
	}
	if !valid {
		if len(entries) == 0 {
			return nil, errors.New("enter at least one absolute HTTP or HTTPS URL")
		}
		return nil, fmt.Errorf("no valid URLs found; %s", entries[0].Error)
	}
	return entries, nil
}

func validateRedirectURL(raw string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return errors.New("enter an absolute HTTP or HTTPS URL")
	}
	if parsed.User != nil {
		return errors.New("URLs containing credentials are not supported")
	}
	return nil
}
