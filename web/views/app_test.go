package views

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"scout/crawler"
	"scout/web/job"
)

func TestPageLinksFavicon(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}
	if !strings.Contains(rendered.String(), `<link rel="icon" type="image/svg+xml" href="/favicon.svg">`) {
		t.Fatal("page does not link the SVG favicon")
	}
}

func TestPageRendersCompactSidebarActions(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}
	body := rendered.String()
	if !strings.Contains(body, `<div class="mb-4 flex gap-2 lg:mb-9 lg:block lg:space-y-2">`) {
		t.Fatal("sidebar actions must preserve the gaps between buttons")
	}
	if count := strings.Count(body, `lg:min-h-7 lg:w-full lg:py-0.5`); count != 3 {
		t.Errorf("compact desktop sidebar button count = %d, want 3", count)
	}
}

func TestPageRendersPixelLogo(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}

	body := rendered.String()
	start := strings.Index(body, `<a href="/" onclick="resetActiveCrawl()"`)
	if start < 0 {
		t.Fatal("page is missing its home link")
	}
	end := strings.Index(body[start:], `</a>`)
	if end < 0 {
		t.Fatal("home link is not closed")
	}
	logo := body[start : start+end]
	for _, want := range []string{
		`class="inline-flex items-center" aria-label="Scout home"`,
		`<svg class="block shrink-0"`,
		`viewBox="0 0 408 104" width="136" height="35"`,
		`fill="currentColor" shape-rendering="crispEdges" aria-hidden="true" focusable="false"`,
		`<rect x="16" y="23" width="54" height="19"></rect>`,
		`<rect x="106" y="23" width="45" height="19"></rect>`,
		`<rect x="187" y="23" width="35" height="19"></rect>`,
		`<rect x="259" y="23" width="19" height="63"></rect>`,
		`<rect x="276" y="85" width="50" height="19"></rect>`,
		`<rect x="366" y="0" width="20" height="88"></rect>`,
	} {
		if !strings.Contains(logo, want) {
			t.Errorf("home link is missing pixel logo markup %q", want)
		}
	}
	if count := strings.Count(logo, "<rect "); count != 18 {
		t.Errorf("pixel logo rectangle count = %d, want 18", count)
	}
	for _, unwanted := range []string{">scout</span>", ">beta</span>"} {
		if strings.Contains(logo, unwanted) {
			t.Errorf("home link still contains %q", unwanted)
		}
	}
}

func TestCrawlFormAcceptsMultipleAddresses(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}

	body := rendered.String()
	for _, want := range []string{
		`hx-post="/crawls/batch"`,
		`onkeydown="submitCrawlFormWithKeyboard(event, this)"`,
		`<textarea id="url" name="url"`,
		`block h-52 min-h-32 w-full resize-y`,
		`px-4 pb-14 pt-3`,
		`absolute bottom-3 right-3 grid h-9 w-24`,
		`form.requestSubmit();`,
		`hx-sync="#crawl-list:drop"`,
		`hx-disable="find button[type=submit]"`,
		`aria-keyshortcuts="Control+Enter Meta+Enter"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("crawl form does not contain %q: %s", want, body)
		}
	}
	if strings.Contains(body, `<form id="crawl-form" onsubmit="submitCrawls(event, this)" class="space-y-7"><div><label for="url"`) && !strings.Contains(body, `<textarea id="url" name="url"`) {
		t.Errorf("modal crawl form does not contain its multi-line URL input: %s", body)
	}
}

func TestCrawlFormSingleOptionIsUncheckedBelowMedia(t *testing.T) {
	var rendered bytes.Buffer
	if err := CrawlForm().Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render form: %v", err)
	}

	body := rendered.String()
	mediaIndex := strings.Index(body, `name="media"`)
	singleIndex := strings.Index(body, `name="single"`)
	if mediaIndex < 0 || singleIndex <= mediaIndex {
		t.Fatalf("single option must follow media option: %s", body)
	}
	inputEnd := strings.Index(body[singleIndex:], ">")
	if inputEnd < 0 || strings.Contains(body[singleIndex:singleIndex+inputEnd], "checked") {
		t.Fatalf("single option must be unchecked by default: %s", body)
	}
	if !strings.Contains(body, `type="checkbox"`) || !strings.Contains(body, "only check links on this page") {
		t.Fatalf("single option is missing its checkbox or label: %s", body)
	}
}

func TestPageRendersPortraitCrawlModal(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}

	body := rendered.String()
	for _, want := range []string{
		`mx-auto mb-auto mt-[clamp(1rem,8vh,4rem)]`,
		`h-[min(38rem,calc(100dvh-2rem-clamp(1rem,8vh,4rem)))] w-[min(51rem,calc(100%-2rem))]`,
		`bg-white`,
		`overflow-hidden rounded-2xl border`,
		`backdrop:bg-[#00000020] backdrop:backdrop-blur-[2px]`,
		`aria-label="Close" title="Close"`,
		`aria-labelledby="crawl-form-heading"`,
		`<h2 id="crawl-form-heading" class="mb-5 flex items-center gap-2 font-display text-[26px] font-medium leading-[1.2]"><span>Check your site</span></h2>`,
		`flex flex-1 items-start min-h-0 overflow-y-auto px-6 pb-8 pt-16`,
		`gap-4 border-t border-line px-6 py-3 sm:px-10`,
		`<kbd class="rounded-sm px-1.5 py-0.5 type-meta ring-1 ring-inset ring-ink/20">ctrl/⌘ + enter</kbd> submit`,
		`<kbd class="rounded-sm px-1.5 py-0.5 type-meta ring-1 ring-inset ring-ink/20">esc</kbd> close`,
		`required rows="9" aria-label="Website addresses" placeholder="Enter website addresses..."`,
		`event.key === "Escape" && modal.open`,
		`closeCrawlModal();`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("crawl modal does not contain %q: %s", want, body)
		}
	}
	if strings.Contains(body, `<h2 class="text-lg font-semibold">New crawl</h2>`) {
		t.Errorf("crawl modal still contains its removed title: %s", body)
	}
}

func TestPageRendersQuickCrawlAsDefaultView(t *testing.T) {
	for _, crawls := range [][]job.Crawl{
		nil,
		{{ID: "crawl-1", URL: "https://example.com", Status: job.StatusCompleted}},
	} {
		var rendered bytes.Buffer
		if err := Page(crawls).Render(context.Background(), &rendered); err != nil {
			t.Fatalf("render page: %v", err)
		}

		body := rendered.String()
		for _, want := range []string{
			`Let's go`,
			`class="relative grid min-h-[420px] place-items-center lg:min-h-[calc(100vh-48px)]"`,
			`class="relative w-full max-w-md py-10 motion-safe:animate-arrive"`,
			`id="quick-crawl-form" hx-post="/crawls/batch"`,
			`name="url" type="text"`,
			`list="recent-urls" autofocus required`,
			`placeholder="quick crawl..."`,
			`name="media" type="checkbox" hidden`,
			`href="/" onclick="resetActiveCrawl()" class="inline-flex items-center" aria-label="Scout home"><svg`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("quick crawl page does not contain %q: %s", want, body)
			}
		}
	}
}

func TestQuickCrawlRendersSubmitButton(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}

	body := rendered.String()
	for _, want := range []string{
		`<div class="relative"><input name="url"`,
		`class="peer min-h-12 w-full`,
		`py-3 pl-4 pr-28`,
		`type="submit" aria-label="Start crawl" title="Start crawl"`,
		`absolute right-1.5 top-1/2 grid h-9 w-24 -translate-y-1/2`,
		`peer-placeholder-shown:hidden`,
		`<svg class="submit-label size-5 in-[.htmx-request]:opacity-0"`,
		`<span class="submit-progress absolute inset-0 hidden items-center justify-center`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("quick crawl form does not contain %q: %s", want, body)
		}
	}
}

func TestQuickCrawlSuggestsRecentURLs(t *testing.T) {
	crawls := []job.Crawl{
		{ID: "crawl-1", URL: "https://example.com"},
		{ID: "crawl-2", URL: "https://example.org/docs"},
	}
	var rendered bytes.Buffer
	if err := Page(crawls).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}

	body := rendered.String()
	for _, want := range []string{
		`autocomplete="url" list="recent-urls"`,
		`<datalist id="recent-urls">`,
		`<option value="https://example.com"></option>`,
		`<option value="https://example.org/docs"></option>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("quick crawl form does not contain %q: %s", want, body)
		}
	}
}

func TestResultsUseCompactColumnsAndPageGutters(t *testing.T) {
	var page bytes.Buffer
	if err := Page(nil).Render(context.Background(), &page); err != nil {
		t.Fatalf("render page: %v", err)
	}
	if !strings.Contains(page.String(), `row-start-3 min-w-0 px-6 pb-8 lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:px-10 lg:pb-12`) {
		t.Error("results container is missing responsive page gutters")
	}

	var rendered bytes.Buffer
	if err := ResultTable("crawl-1", testResultsPage([]crawler.LinkResult{{
		URL: "https://example.com/page", Err: errors.New("request failed"),
		ResponseType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		ResponseTime: 123456 * time.Millisecond, ResponseSize: 123456789,
	}}), "all", "").Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render results: %v", err)
	}
	for _, want := range []string{
		`overflow-x-auto`, `w-full min-w-[42rem]`,
		`w-px whitespace-nowrap pb-3 pr-4 font-normal">Status`,
		`w-px whitespace-nowrap pb-3 pr-4 font-normal">Type`,
		`w-px whitespace-nowrap pb-3 pr-4 text-right font-normal">Time`,
		`w-px whitespace-nowrap pb-3 text-right font-normal">Size`,
		`w-px whitespace-nowrap py-2 pr-4 type-meta text-amber-700">Error`,
		`block w-[90px] truncate" title="application/vnd.openxmlformats-officedocument.wordprocessingml.document"`,
		`w-px whitespace-nowrap py-2 pr-4 text-right type-meta">123456ms`,
		`w-px whitespace-nowrap py-2 text-right type-meta">117.7 MB`,
	} {
		if !strings.Contains(rendered.String(), want) {
			t.Errorf("compact results do not contain %q", want)
		}
	}
}

func TestPageUsesTailwindStyling(t *testing.T) {
	var rendered bytes.Buffer
	if err := Page(nil).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render page: %v", err)
	}
	body := rendered.String()
	if strings.Contains(body, "<style>") {
		t.Error("page contains a standalone CSS override block")
	}
	for _, want := range []string{
		`<style type="text/tailwindcss">`,
		`--font-content: "Geist", sans-serif;`,
		`--font-system: "DM Mono", monospace;`,
		`--font-display: "Lora", serif;`,
		`@utility type-content`,
		`font-family: var(--font-content);`,
		`font-size: 0.875rem;`,
		`line-height: 1.25rem;`,
		`@utility type-meta`,
		`font-family: var(--font-system);`,
		`font-size: 0.75rem;`,
		`line-height: 1rem;`,
		`bg-surface type-content tracking-normal`,
		`in-[.htmx-request]:opacity-0`,
		`in-[.htmx-request]:inline-flex`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing Tailwind styling %q", want)
		}
	}
	if count := strings.Count(body, "font-display text-[26px]"); count != 2 {
		t.Errorf("serif heading count = %d, want 2", count)
	}
}

func TestTypographyRolesAcrossViews(t *testing.T) {
	crawl := job.Crawl{
		ID: "123e4567-e89b-12d3-a456-426614174000", URL: "https://example.com/",
		Status: job.StatusCompleted,
		Result: &crawler.CrawlResult{Links: []crawler.LinkResult{
			{URL: "https://example.com/page", StatusCode: 200, ResponseType: "text/html", Backlinks: []string{"https://example.com/"}},
		}},
	}
	running := crawl
	running.Status = job.StatusRunning
	failed := crawl
	failed.Status = job.StatusFailed
	failed.Error = "Unable to crawl."
	cancelled := crawl
	cancelled.Status = job.StatusCancelled
	for _, test := range []struct {
		name      string
		component templ.Component
		want      []string
	}{
		{"page", Page([]job.Crawl{crawl}), []string{
			`lg:grid-cols-[350px_minmax(0,1fr)]`,
			`--color-surface: #fafafa;`, `--color-action: #252525;`,
			`--color-running: #39ff14;`, `--color-danger: #c5442d;`,
			`type-content font-medium text-[#888]">Recent</h2>`,
			`type-meta in-[.htmx-request]:inline-flex">Queuing...</span>`,
		}},
		{"empty", EmptyState(), []string{`type-content text-ink/45">No activity yet.</p>`}},
		{"history", CrawlRow(crawl), []string{`truncate type-content font-medium">example.com</span>`, `gap-y-1 type-meta text-ink/40`}},
		{"completed", CrawlResults(job.Summarize(crawl)), []string{
			`rounded-lg bg-neutral-200/60`,
			`text-black bg-success">completed</span>`,
			`type-meta text-ink/60" title=`,
			`font-display text-[26px] font-medium leading-[1.2]">Results</h1>`,
			`break-all type-content font-medium">example.com</span>`,
			`<dt class="type-content text-ink/40">Checked</dt>`,
			`<dd class="mt-1 type-meta font-medium">1</dd>`,
			`id="result-list"`,
			`hx-trigger="load"`,
			`pl-9 pr-3 type-content text-ink`,
		}},
		{"running", CrawlResults(job.Summarize(running)), []string{`justify-between type-meta"><span>Crawling</span>`}},
		{"failed", CrawlResults(job.Summarize(failed)), []string{`type-content text-danger">Unable to crawl.</p>`}},
		{"cancelled", CrawlResults(job.Summarize(cancelled)), []string{`text-black bg-stone-300">cancelled</span>`, `Crawl cancelled. 0 checked.`}},
		{"backlinks", BacklinksRow(0, []string{"https://example.com/"}), []string{
			`type-content text-ink/40">Backlinks</p>`, `truncate type-content text-ink/65">https://example.com/</span>`,
		}},
		{"validation", FormError("Invalid address."), []string{`type-content text-ink">Invalid address.</p>`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := test.component.Render(context.Background(), &rendered); err != nil {
				t.Fatalf("render: %v", err)
			}
			body := rendered.String()
			for _, want := range test.want {
				if !strings.Contains(body, want) {
					t.Errorf("missing typography or theme contract %q", want)
				}
			}
			for _, retired := range []string{
				"--color-paper", "--color-modal", "--color-activity", "--color-moss", "--color-led", "--color-coral", "--color-beta",
				"bg-activity", "bg-moss", "text-moss", "ring-moss", "border-moss", "bg-led", "bg-coral", "text-coral", "bg-beta",
				"font-sans", "font-mono", "font-serif", "font-inherit",
				"text-xs", "text-sm", "text-lg", "text-xl", "text-2xl", "text-[9px]", "text-[10px]", "text-[11px]", "text-[13px]", "text-[0.625rem]",
			} {
				if strings.Contains(body, retired) {
					t.Errorf("contains retired typography or theme token %q", retired)
				}
			}
		})
	}
}

func TestCrawlResultsPanelLayout(t *testing.T) {
	crawl := job.Crawl{
		ID: "123e4567-e89b-12d3-a456-426614174000", URL: "https://example.com/docs/",
		Status: job.StatusCompleted, Result: &crawler.CrawlResult{},
	}
	var rendered bytes.Buffer
	if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render results: %v", err)
	}

	body := rendered.String()
	previous := -1
	for _, want := range []string{
		`class="results-filter pt-12`,
		`<h1 id="results-heading" class="mb-3 font-display text-[26px] font-medium leading-[1.2]">Results</h1>`,
		`class="w-full min-w-0 rounded-lg bg-neutral-200/60 px-5 py-3 sm:px-6 lg:w-3/4"`,
		`<p class="flex flex-wrap items-center gap-x-3 gap-y-1">`,
		`title="` + crawl.ID + `"`,
		`class="flex min-w-0 items-center gap-2"`,
		`>example.com</span>`,
		`href="https://example.com/docs/"`,
		`target="_blank" rel="noreferrer" aria-label="Open https://example.com/docs/ in a new tab" title="Open in new tab"`,
		`<svg class="size-4"`,
		`<path d="M15 3h6v6"></path><path d="M10 14 21 3"></path><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"></path>`,
		`>completed</span></p><dl class="mt-4 grid grid-cols-2 gap-y-3 sm:grid-cols-4">`,
		`>Checked</dt>`,
		`>Warnings</dt>`,
		`>Duration</dt>`,
		`>4xx / 5xx</dt>`,
		`</dl></div><div class="mt-5"`,
		`aria-label="Filter results"`,
	} {
		offset := previous + 1
		index := strings.Index(body[offset:], want)
		if index < 0 {
			t.Fatalf("results panel missing or misordered %q: %s", want, body)
		}
		previous = offset + index
	}
	if got := strings.Count(body, "<a "); got != 1 {
		t.Errorf("results panel should only link the external-link icon, got %d links", got)
	}
	if strings.Contains(body, ">https://example.com/docs/<") {
		t.Error("results panel should not display the full URL as a second row")
	}
}

func TestFormatMilliseconds(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		want     string
	}{
		{name: "sub-second", duration: 246 * time.Millisecond, want: "246ms"},
		{name: "multiple seconds", duration: 2*time.Second + 15*time.Millisecond, want: "2015ms"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatMilliseconds(test.duration); got != test.want {
				t.Fatalf("formatMilliseconds(%s) = %q, want %q", test.duration, got, test.want)
			}
		})
	}
}

func TestFormatSize(t *testing.T) {
	tests := []struct {
		name  string
		bytes int64
		want  string
	}{
		{name: "empty", bytes: 0, want: "-"},
		{name: "bytes", bytes: 512, want: "512 B"},
		{name: "kilobytes", bytes: 14 * 1024, want: "14.0 KB"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatSize(test.bytes); got != test.want {
				t.Fatalf("formatSize(%d) = %q, want %q", test.bytes, got, test.want)
			}
		})
	}
}

func TestStatusDotClass(t *testing.T) {
	cleanResult := crawler.CrawlResult{Links: []crawler.LinkResult{{StatusCode: 200}}}
	warningResult := crawler.CrawlResult{Links: []crawler.LinkResult{{StatusCode: 404}}}
	tests := []struct {
		name  string
		crawl job.Crawl
		want  string
	}{
		{name: "queued", crawl: job.Crawl{Status: job.StatusQueued}, want: "bg-ink"},
		{name: "running", crawl: job.Crawl{Status: job.StatusRunning}, want: "bg-ink"},
		{name: "failed", crawl: job.Crawl{Status: job.StatusFailed}, want: "bg-danger"},
		{name: "completed without result", crawl: job.Crawl{Status: job.StatusCompleted}, want: "bg-success"},
		{name: "completed clean", crawl: job.Crawl{Status: job.StatusCompleted, Result: &cleanResult}, want: "bg-success"},
		{name: "completed with warnings", crawl: job.Crawl{Status: job.StatusCompleted, Result: &warningResult}, want: "bg-amber-400"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := statusDotClass(test.crawl)
			if !strings.Contains(got, test.want) {
				t.Fatalf("statusDotClass(%+v) = %q, want class %q", test.crawl, got, test.want)
			}
			if strings.Contains(got, "animate-") {
				t.Fatalf("statusDotClass(%+v) = %q, want a static terminal-state dot", test.crawl, got)
			}
		})
	}
}

func TestResultStatusMatchesHistoryIndicator(t *testing.T) {
	for _, crawl := range []job.Crawl{
		{Status: job.StatusCompleted},
		{Status: job.StatusCompleted, Result: &crawler.CrawlResult{Links: []crawler.LinkResult{{StatusCode: 200}}}},
		{Status: job.StatusCompleted, Result: &crawler.CrawlResult{Links: []crawler.LinkResult{{StatusCode: 404}}}},
		{Status: job.StatusFailed},
		{Status: job.StatusCancelled},
		{Status: job.StatusQueued},
		{Status: job.StatusRunning},
	} {
		got := resultStatusClass(crawl)
		want := statusBackgroundClass(crawl)
		if crawl.Status == job.StatusQueued || crawl.Status == job.StatusRunning {
			want = "bg-running"
		}
		if !strings.HasSuffix(got, "text-black "+want) {
			t.Errorf("resultStatusClass(%+v) = %q, want black text and %q", crawl, got, want)
		}
	}
}

func TestCrawlRowUsesPingForActiveCrawl(t *testing.T) {
	for _, status := range []job.Status{job.StatusQueued, job.StatusRunning} {
		t.Run(string(status), func(t *testing.T) {
			var rendered bytes.Buffer
			crawl := job.Crawl{ID: "crawl-1", URL: "https://example.com", Status: status}
			if err := CrawlRow(crawl).Render(context.Background(), &rendered); err != nil {
				t.Fatalf("render crawl row: %v", err)
			}

			body := rendered.String()
			if !strings.Contains(body, `class="relative flex size-2 shrink-0"`) || !strings.Contains(body, "animate-ping rounded-full bg-running") || !strings.Contains(body, "relative inline-flex size-2 rounded-full bg-running") {
				t.Fatalf("active crawl row does not contain the ping indicator: %s", body)
			}
		})
	}
}

func TestCrawlRowRendersLifecycleControls(t *testing.T) {
	for _, status := range []job.Status{job.StatusQueued, job.StatusRunning, job.StatusFailed, job.StatusCompleted, job.StatusCancelled} {
		t.Run(string(status), func(t *testing.T) {
			var rendered bytes.Buffer
			crawl := job.Crawl{ID: "crawl-1", URL: "https://example.com", Status: status}
			if err := CrawlRow(crawl).Render(context.Background(), &rendered); err != nil {
				t.Fatalf("render crawl row: %v", err)
			}

			body := rendered.String()
			for _, want := range []string{
				`hover:bg-neutral-200/60`,
				`group-hover:bg-neutral-200/60`,
				`active:bg-neutral-200/60`,
				`aria-[current=true]:bg-neutral-200/60`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("crawl row does not contain interaction background %q", want)
				}
			}
			hasReplay := strings.Contains(body, `aria-label="Replay crawl"`)
			if hasReplay != (status == job.StatusCompleted) {
				t.Fatalf("status %q replay control = %t, want %t: %s", status, hasReplay, status == job.StatusCompleted, body)
			}
			if status == job.StatusCompleted {
				for _, want := range []string{`hx-post="/crawls/crawl-1/replay"`, `hx-target="#crawl-list"`, `hx-swap="afterbegin"`, `hx-disable="this"`} {
					if !strings.Contains(body, want) {
						t.Errorf("completed crawl replay control does not contain %q: %s", want, body)
					}
				}
			}
			active := status == job.StatusQueued || status == job.StatusRunning
			if hasStop := strings.Contains(body, `aria-label="Stop crawl"`); hasStop != active {
				t.Fatalf("status %q stop control = %t, want %t", status, hasStop, active)
			}
			if active {
				for _, want := range []string{`class="group relative"`, `bg-stone-200`, `hx-post="/crawls/crawl-1/cancel"`, `hx-target="#crawl-crawl-1"`, `hx-swap="outerHTML"`, `hx-disable="this"`, `class="pr-8"`} {
					if !strings.Contains(body, want) {
						t.Errorf("active crawl stop control does not contain %q: %s", want, body)
					}
				}
			}
		})
	}
}

func TestIsWarningResult(t *testing.T) {
	tests := []struct {
		name string
		link crawler.LinkResult
		want bool
	}{
		{name: "success", link: crawler.LinkResult{StatusCode: 200}},
		{name: "redirect", link: crawler.LinkResult{StatusCode: 301}, want: true},
		{name: "client error", link: crawler.LinkResult{StatusCode: 404}, want: true},
		{name: "server error", link: crawler.LinkResult{StatusCode: 503}, want: true},
		{name: "outside HTTP status range", link: crawler.LinkResult{StatusCode: 600}, want: true},
		{name: "request error", link: crawler.LinkResult{Err: errors.New("request failed")}, want: true},
		{name: "slow", link: crawler.LinkResult{StatusCode: 200, Slow: true}, want: true},
		{name: "oversize", link: crawler.LinkResult{StatusCode: 200, Oversize: true}, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isWarningResult(test.link); got != test.want {
				t.Fatalf("isWarningResult(%#v) = %t, want %t", test.link, got, test.want)
			}
		})
	}
}

func TestCrawlResultsLoadsWarningsFirst(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200},
		{URL: "https://example.com/missing", StatusCode: 404},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`id="filter-all-123e4567-e89b-12d3-a456-426614174000" name="view" value="all" type="radio"`,
		`id="filter-warnings-123e4567-e89b-12d3-a456-426614174000" name="view" value="warnings" type="radio" checked`,
		`/results/rows?page=1&amp;q=&amp;view=warnings`,
		`hx-sync:inherited="closest .results-filter:replace"`,
		`<fieldset class="flex items-center gap-1" aria-label="Filter results">`,
		`peer-not-checked/all:hover:bg-neutral-100 peer-checked/all:bg-neutral-100 peer-checked/all:text-ink`,
		`peer-not-checked/warnings:hover:bg-neutral-100 peer-checked/warnings:bg-amber-400 peer-checked/warnings:text-black`,
		`peer-focus-visible/all:outline-2`,
		`peer-focus-visible/warnings:outline-2`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain %q", want)
		}
	}
	if strings.Contains(html, `value="all" type="radio" checked`) {
		t.Error("rendered warning results select the All filter")
	}
	if strings.Contains(html, `class="result-group"`) || strings.Contains(html, "https://example.com/missing") {
		t.Error("summary response includes result rows before the initial page request")
	}
}

func TestCrawlResultsDefaultsToAllFilterWithoutWarnings(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	if !strings.Contains(html, `value="all" type="radio" checked`) {
		t.Error("rendered clean results do not select the All filter")
	}
	if strings.Contains(html, `value="warnings" type="radio" checked`) {
		t.Error("rendered clean results select the Warnings only filter")
	}
}

func TestCrawlResultsUsesCrawlSpecificFilterIdentity(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{{URL: "https://example.com", StatusCode: 200}}}

	for _, crawlID := range []string{"crawl-clean", "crawl-warning"} {
		var output bytes.Buffer
		crawl := job.Crawl{ID: crawlID, URL: "https://example.com/", Status: job.StatusCompleted, Result: &result}
		if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &output); err != nil {
			t.Fatalf("Render() error = %v", err)
		}

		html := output.String()
		for _, want := range []string{`id="filter-all-` + crawlID + `"`, `id="filter-warnings-` + crawlID + `"`, `name="view"`} {
			if !strings.Contains(html, want) {
				t.Errorf("rendered crawl %q does not contain %q", crawlID, want)
			}
		}
	}
}

func TestCrawlResultsRendersServerSideAddressFilter(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/products/widget", StatusCode: 200},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`type="search" aria-label="Filter addresses" placeholder="filter addresses"`,
		`name="q"`,
		`hx-get="/crawls/123e4567-e89b-12d3-a456-426614174000/results/rows"`,
		`hx-trigger="input changed delay:300ms, search"`,
		`hx-include:inherited="closest .results-filter"`,
		`hx-target:inherited="#result-list"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain %q", want)
		}
	}
}

func TestCrawlResultsHighlightsWarningValues(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/slow", StatusCode: 200, ResponseTime: 750 * time.Millisecond, ResponseSize: 512, Slow: true},
		{URL: "https://example.com/large.pdf", StatusCode: 200, ResponseTime: 20 * time.Millisecond, ResponseSize: 30 * 1024 * 1024, Oversize: true},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := CrawlResults(job.Summarize(crawl)).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if err := ResultTable(crawl.ID, testResultsPage(result.Links), "all", "").Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}

	html := output.String()
	for _, want := range []string{
		`class="mt-1 type-meta font-medium text-amber-700">2</dd>`,
		`class="mt-1 type-meta font-medium text-amber-700">0 / 0</dd>`,
		`class="w-px whitespace-nowrap py-2 pr-4 text-right type-meta text-amber-700">750ms</td>`,
		`class="w-px whitespace-nowrap py-2 text-right type-meta text-amber-700">30.0 MB</td>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain warning styling %q", want)
		}
	}
	for _, unwanted := range []string{
		`text-amber-700">512 B</td>`,
		`text-amber-700">20ms</td>`,
	} {
		if strings.Contains(html, unwanted) {
			t.Errorf("rendered results incorrectly contain warning styling %q", unwanted)
		}
	}
}

func TestCrawlResultsHighlightsNonSuccessStatuses(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200},
		{URL: "https://example.com/slow", StatusCode: 200, Slow: true},
		{URL: "https://example.com/large", StatusCode: 200, Oversize: true},
		{URL: "https://example.com/redirect", StatusCode: 301},
		{URL: "https://example.com/missing", StatusCode: 404},
		{URL: "https://example.com/error", Err: errors.New("request failed")},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := ResultTable(crawl.ID, testResultsPage(result.Links), "all", "").Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	neutralStatus := `class="w-px whitespace-nowrap py-2 pr-4 type-meta">200</td>`
	if got := strings.Count(html, neutralStatus); got != 3 {
		t.Errorf("rendered results contain %d neutral 200 statuses, want 3", got)
	}
	for _, want := range []string{
		`class="w-px whitespace-nowrap py-2 pr-4 type-meta text-amber-700">301</td>`,
		`class="w-px whitespace-nowrap py-2 pr-4 type-meta text-amber-700">404</td>`,
		`class="w-px whitespace-nowrap py-2 pr-4 type-meta text-amber-700">Error</td>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain warning status styling %q", want)
		}
	}
}

func TestResultCellsReservesDisclosureSpace(t *testing.T) {
	for _, expandable := range []bool{false, true} {
		name := "without-backlinks"
		slot := `<span class="size-3 shrink-0" aria-hidden="true"></span>`
		if expandable {
			name = "with-backlinks"
			slot = `<button type="button" class="backlink-toggle`
		}
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			link := crawler.LinkResult{URL: "https://example.com/"}
			if err := ResultCells(link, expandable).Render(context.Background(), &output); err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			want := `<div class="flex min-w-0 items-center gap-2">` + slot
			if !strings.Contains(output.String(), want) {
				t.Errorf("result does not reserve a fixed-size disclosure slot before the URL: want %q", want)
			}
		})
	}
}

func TestCrawlResultsLazilyRendersBacklinkDisclosure(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{
			URL:        "https://example.com/target",
			StatusCode: 200,
			Backlinks:  []string{"https://example.com/source"},
		},
		{URL: "https://example.com/unreferenced", StatusCode: 200},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := ResultTable(crawl.ID, testResultsPage(result.Links), "all", "").Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`aria-label="Toggle backlinks"`,
		`aria-expanded="false"`,
		`aria-controls="backlinks-0"`,
		`hx-get="/crawls/123e4567-e89b-12d3-a456-426614174000/results/0/backlinks"`,
		`hx-trigger="load-backlinks"`,
		`id="backlinks-0"`,
		`>1 refs</span>`,
		`aria-label="Open https://example.com/target in a new tab"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain %q", want)
		}
	}
	if strings.Contains(html, "https://example.com/source") {
		t.Error("initial result HTML contains backlinks that should be loaded on demand")
	}
	if strings.Contains(html, `href="https://example.com/target">https://example.com/target</a>`) {
		t.Error("result URL text is still rendered as the external link")
	}
	if strings.Contains(html, `/results/1/backlinks`) {
		t.Error("result without backlinks has toggle capability")
	}
}

func TestURLPresentationPreservesEncodedTargets(t *testing.T) {
	rawURL := "https://www.buddlefindlay.com/%E4%B8%AD%E6%96%87/#%E5%B7%A5%E4%BD%9C%E4%BA%AE%E7%82%B9"
	displayURL := "https://www.buddlefindlay.com/\u4e2d\u6587/#\u5de5\u4f5c\u4eae\u70b9"
	var output bytes.Buffer
	if err := ResultTable("crawl", testResultsPage([]crawler.LinkResult{{URL: rawURL}}), "all", "").Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		">" + displayURL + "</span>",
		`href="` + rawURL + `"`,
		`aria-label="Open ` + displayURL + ` in a new tab"`,
		`data-address="` + rawURL + `"`,
		`data-display-address="` + displayURL + `"`,
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("result HTML does not contain %q", want)
		}
	}
	output.Reset()
	if err := BacklinksRow(0, []string{rawURL}).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{">" + displayURL + "</span>", `href="` + rawURL + `"`, `aria-label="Open ` + displayURL + ` in a new tab"`} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("backlink HTML does not contain %q", want)
		}
	}
	output.Reset()
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "function filterAddresses") {
		t.Error("page still includes the client-side-only address filter")
	}
}

func testResultsPage(links []crawler.LinkResult) job.ResultsPage {
	page := job.ResultsPage{}
	for index, link := range links {
		page.Rows = append(page.Rows, job.IndexedResult{Index: index, Link: link})
	}
	return page
}

func TestBacklinksRowRendersBacklinkList(t *testing.T) {
	var output bytes.Buffer
	if err := BacklinksRow(3, []string{
		"https://example.com/first",
		"https://example.com/second",
	}).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{`id="backlinks-3"`, `<div class="pl-2">`, "Backlinks", "https://example.com/first", "https://example.com/second"} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered backlinks do not contain %q", want)
		}
	}
	if strings.Contains(html, "border-l-") {
		t.Error("rendered backlinks contain a vertical border")
	}
}

func TestPageRendersBinControl(t *testing.T) {
	var output bytes.Buffer
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{">Clear history</span>", `hx-delete="/crawls"`, `hx-target="#crawl-list"`} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page does not contain %q", want)
		}
	}
	if strings.Contains(html, "hx-confirm") {
		t.Error("rendered Bin control contains a confirmation dialog")
	}
}

func TestPageResetsFromActivityPanelBackground(t *testing.T) {
	var output bytes.Buffer
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`<aside onclick="resetFromActivityPanel(event)"`,
		`if (event.target.closest("button, a")) return;`,
		`document.querySelector('[aria-label="Scout home"]').click();`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page does not contain %q", want)
		}
	}
}

func TestPageRendersNewCrawlShortcut(t *testing.T) {
	var output bytes.Buffer
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{`event.ctrlKey && event.key.toLowerCase() === "k"`, `<kbd class="ml-auto rounded bg-transparent`, `text-ink/60 opacity-0`, `group-hover:opacity-100`, `>Ctrl+K</kbd>`} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page does not contain %q", want)
		}
	}
	if strings.Contains(html, "ctrl+enter") {
		t.Error("rendered page still contains the old Ctrl+Enter shortcut")
	}
}

func TestPageUsesHTMX4(t *testing.T) {
	var output bytes.Buffer
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`https://unpkg.com/htmx.org@4.0.0/dist/htmx.min.js`,
		`htmx:after:request`,
		`event.detail.ctx`,
		`context.response.raw.ok`,
		`context.response.raw.headers.get("HX-Retarget")`,
		`function obsoleteRequest(context)`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page does not contain %q", want)
		}
	}
	for _, obsolete := range []string{"htmx:beforeSwap", "htmx:afterRequest", "event.detail.xhr", "hx-disabled-elt"} {
		if strings.Contains(html, obsolete) {
			t.Errorf("rendered page still contains obsolete htmx 2 API %q", obsolete)
		}
	}
}
