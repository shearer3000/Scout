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
		preset.CrawlerPreset{ID: "first", Name: "First preset", Domains: []string{"first.example", "second.example"}},
		preset.CrawlerPreset{ID: "second", Name: "Second preset", Domains: []string{"third.example"}},
	).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	if !strings.Contains(body, "--preset-panel-width: min(29.5rem, calc(100vw - 5rem))") {
		t.Fatal("preset flyout must use the wider width while preserving its mobile limit")
	}
	start := strings.Index(body, `<dialog id="preset-panel"`)
	if start < 0 {
		t.Fatal("preset panel is missing")
	}
	panel := strings.SplitN(body[start:], "</dialog>", 2)[0]
	if strings.Contains(panel, "border-b") || strings.Contains(panel, "border-t") {
		t.Fatal("preset panel still contains horizontal dividers")
	}
	if strings.Count(panel, `class="preset-card `) != 2 ||
		strings.Count(panel, "rounded-lg bg-zinc-800 p-4 text-left text-white hover:bg-zinc-700") != 2 {
		t.Fatal("each preset must be a rounded zinc-800 card with zinc-700 hover")
	}
	buttonStart := strings.Index(panel, `<button type="submit"`)
	if buttonStart < 0 {
		t.Fatal("preset card is not a submit button")
	}
	card := strings.SplitN(panel[buttonStart:], "</button>", 2)[0]
	for _, want := range []string{
		`aria-label="Run Preset: First preset"`, `aria-describedby="preset-domains-0"`,
		">First preset</span>", ">first.example</span>", ">second.example</span>",
		`class="preset-add `, `d="M12 5v14"`, `d="M5 12h14"`,
		"disabled:cursor-wait", "disabled:opacity-60",
	} {
		if !strings.Contains(card, want) {
			t.Errorf("clickable preset card is missing %q", want)
		}
	}
	if strings.Index(card, `class="preset-add `) < strings.Index(card, ">second.example</span>") {
		t.Fatal("plus icon must remain below the domain list")
	}
	if strings.Contains(card, ">Run Preset</span>") || strings.Contains(card, `class="form-errors`) {
		t.Fatal("card still has the old button label or contains its error feedback")
	}
}
