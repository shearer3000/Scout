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
	Group   string   `json:"group,omitempty"`
	Domains []string `json:"domains"`
}

type presetGroup struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Domains []string `json:"domains"`
}

type rawPreset struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Group   string        `json:"group,omitempty"`
	Domains []string      `json:"domains,omitempty"`
	Groups  []presetGroup `json:"groups,omitempty"`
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
	var raw []rawPreset
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode presets: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("presets must be a JSON array")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("presets must contain exactly one JSON array")
	}
	presets := make([]CrawlerPreset, 0, len(raw))
	seenClients := make(map[string]bool)
	seenPresets := make(map[string]bool)
	for index, item := range raw {
		item.ID = strings.TrimSpace(item.ID)
		item.Name = strings.TrimSpace(item.Name)
		item.Group = strings.TrimSpace(item.Group)
		if item.ID == "" || item.Name == "" {
			return nil, fmt.Errorf("preset %d requires an id and name", index+1)
		}
		if seenClients[item.ID] {
			return nil, fmt.Errorf("duplicate preset id %q", item.ID)
		}
		seenClients[item.ID] = true
		if len(item.Groups) > 0 {
			if len(item.Domains) > 0 || item.Group != "" {
				return nil, fmt.Errorf("preset %q cannot combine groups with top-level domains or group", item.ID)
			}
			seenGroups := make(map[string]bool)
			for groupIndex, group := range item.Groups {
				group.ID = strings.TrimSpace(group.ID)
				group.Name = strings.TrimSpace(group.Name)
				if group.ID == "" || group.Name == "" || len(group.Domains) == 0 {
					return nil, fmt.Errorf("preset %q group %d requires an id, name, and domains", item.ID, groupIndex+1)
				}
				if seenGroups[group.ID] {
					return nil, fmt.Errorf("preset %q has duplicate group id %q", item.ID, group.ID)
				}
				seenGroups[group.ID] = true
				id := item.ID + ":" + group.ID
				if seenPresets[id] {
					return nil, fmt.Errorf("duplicate preset id %q", id)
				}
				seenPresets[id] = true
				domains, err := validateDomains(id, group.Domains)
				if err != nil {
					return nil, err
				}
				presets = append(presets, CrawlerPreset{
					ID:      id,
					Name:    item.Name,
					Group:   group.Name,
					Domains: domains,
				})
			}
			continue
		}
		if len(item.Domains) == 0 {
			return nil, fmt.Errorf("preset %d requires an id, name, and domains", index+1)
		}
		if seenPresets[item.ID] {
			return nil, fmt.Errorf("duplicate preset id %q", item.ID)
		}
		seenPresets[item.ID] = true
		domains, err := validateDomains(item.ID, item.Domains)
		if err != nil {
			return nil, err
		}
		presets = append(presets, CrawlerPreset{
			ID:      item.ID,
			Name:    item.Name,
			Group:   item.Group,
			Domains: domains,
		})
	}
	return presets, nil
}

func validateDomains(presetID string, rawDomains []string) ([]string, error) {
	domains := make([]string, len(rawDomains))
	for domainIndex, domain := range rawDomains {
		domain = strings.TrimSpace(domain)
		address := domain
		if !strings.Contains(address, "://") {
			address = "https://" + strings.TrimPrefix(address, "//")
		}
		parsed, err := url.ParseRequestURI(address)
		if err != nil || parsed.Host == "" || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("preset %q contains invalid HTTP(S) address %q", presetID, domain)
		}
		domains[domainIndex] = domain
	}
	return domains, nil
}
