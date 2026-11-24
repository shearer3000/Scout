package views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"scout/web/preset"
)

func TestPresetPanelUsesClickableCardsWithoutDividers(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil,
		preset.CrawlerPreset{ID: "first", Name: "First preset", Group: "Test", Domains: []string{"first.example", "second.example"}},
		preset.CrawlerPreset{ID: "second", Name: "Second preset", Group: "Prod", Domains: []string{"third.example"}},
		preset.CrawlerPreset{ID: "third", Name: "Ungrouped preset", Domains: []string{"fourth.example"}},
	).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	if !strings.Contains(body, "--preset-panel-width: min(29.5rem, calc(100vw - 5rem))") {
		t.Fatal("preset flyout must use the wider width while preserving its mobile limit")
	}
	for _, want := range []string{
		`id="preset-preview"`,
		".preset-domains-inline",
		"showPresetPreview(this)",
		"hidePresetPreview()",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing floating preview markup/styles %q", want)
		}
	}
	start := strings.Index(body, `<dialog id="preset-panel"`)
	if start < 0 {
		t.Fatal("preset panel is missing")
	}
	panel := strings.SplitN(body[start:], "</dialog>", 2)[0]
	if strings.Contains(panel, "border-b") || strings.Contains(panel, "border-t") {
		t.Fatal("preset panel still contains horizontal dividers")
	}
	if strings.Index(panel, `id="preset-preview"`) < strings.Index(panel, `id="preset-list"`) {
		t.Fatal("preset preview must sit at the bottom of the preset flyout below the list")
	}
	if strings.Count(panel, `class="preset-card `) != 3 ||
		strings.Count(panel, "rounded-lg bg-zinc-800 p-4 text-left text-white hover:bg-zinc-700") != 3 {
		t.Fatal("each preset must be a rounded zinc-800 card with zinc-700 hover")
	}
	buttonStart := strings.Index(panel, `<button type="submit"`)
	if buttonStart < 0 {
		t.Fatal("preset card is not a submit button")
	}
	card := strings.SplitN(panel[buttonStart:], "</button>", 2)[0]
	for _, want := range []string{
		`aria-label="Run Preset: First preset (Test)"`, `aria-describedby="preset-domains-0"`,
		">First preset</span>", ">Test</span>", `class="preset-domains preset-domains-inline`,
		">first.example</span>", ">second.example</span>",
		`class="preset-add `, `d="M12 5v14"`, `d="M5 12h14"`,
		"disabled:cursor-wait", "disabled:opacity-60",
	} {
		if !strings.Contains(card, want) {
			t.Errorf("clickable preset card is missing %q", want)
		}
	}
	if strings.Index(card, `class="preset-add `) > strings.Index(card, `class="preset-domains `) {
		t.Fatal("plus icon must stay in the card header")
	}
	if !strings.Contains(panel, `bg-amber-500/20 text-amber-300`) {
		t.Fatal("prod group badge must use distinct highlight styling")
	}
	if !strings.Contains(panel, `aria-label="Run Preset: Ungrouped preset"`) {
		t.Fatal("ungrouped preset must omit empty group from aria-label")
	}
	if strings.Contains(card, ">Run Preset</span>") || strings.Contains(card, `class="form-errors`) {
		t.Fatal("card still has the old button label or contains its error feedback")
	}
}
