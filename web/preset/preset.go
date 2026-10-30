package preset

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

type CrawlerPreset struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Domains []string `json:"domains"`
}

func Load(path string) ([]CrawlerPreset, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return Decode(file)
}

func Decode(reader io.Reader) ([]CrawlerPreset, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var presets []CrawlerPreset
	if err := decoder.Decode(&presets); err != nil {
		return nil, fmt.Errorf("decode presets: %w", err)
	}
	if presets == nil {
		return nil, fmt.Errorf("presets must be a JSON array")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("presets must contain exactly one JSON array")
	}
	seen := make(map[string]bool)
	for index := range presets {
		item := &presets[index]
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		if item.ID == "" || item.Name == "" || len(item.Domains) == 0 {
			return nil, fmt.Errorf("preset %d requires an id, name, and domains", index+1)
		}
		if seen[item.ID] {
			return nil, fmt.Errorf("duplicate preset id %q", item.ID)
		}
		seen[item.ID] = true
		for domainIndex, domain := range item.Domains {
			domain = strings.TrimSpace(domain)
			address := domain
			if !strings.Contains(address, "://") {
				address = "https://" + strings.TrimPrefix(address, "//")
			}
			parsed, err := url.ParseRequestURI(address)
			if err != nil || parsed.Host == "" || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return nil, fmt.Errorf("preset %q contains invalid HTTP(S) address %q", item.ID, domain)
			}
			item.Domains[domainIndex] = domain
		}
	}
	return presets, nil
}
