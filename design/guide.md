# Web Runner Design

## Typography

The favicon remains a plain ink (`#202020`) serif S on a transparent background, with no border. It requests Lora, falling back to Georgia or the system serif font when Lora is unavailable. It is served from `/favicon.svg` and embedded in the web executable.

- `type-content`: Geist, 14px (0.875rem), 20px line height. Domains, URLs, labels, buttons, inputs, placeholders, watermarks, and messages.
- `type-meta`: DM Mono, 12px (0.75rem), 16px line height. Job IDs, timestamps, statuses, counts, response types, durations, sizes, keyboard chords, and the results table legend.
- The body defaults to `type-content`. Apply `type-meta` to metadata rather than mixed-content containers.
- Metric labels and section labels are content; metric values are metadata. Keyboard descriptions are content; the keys are metadata.
- Exceptions: `Let's go`, `Check your site`, and `Results` use Lora at 26px.
- Use spacing, colour, and normal/medium weight for hierarchy, not additional text sizes. New crawl, Clear history, All, and Warnings only use medium (`font-medium`, 500) to distinguish controls from normal text. Icons have independent dimensions.

The header wordmark is a transparent inline pixel SVG in ink, rendered at 136 by 35px with a tightly cropped `0 0 408 104` viewBox matching the sample pixel artwork proportions; `shape-rendering="crispEdges"` keeps the edges sharp. The home link supplies the accessible name, so the SVG is hidden from assistive technology. The favicon is unchanged.

## Theme Tokens

The theme is defined in `web/views/app.templ`.

| Token | Value | Role |
| --- | --- | --- |
| `font-content` | Geist, sans-serif | Proportional content |
| `font-system` | DM Mono, monospace | System metadata |
| `font-display` | Lora, serif | Quick-crawl, modal, and results headings |
| `ink` | `#202020` | Text |
| `line` | `#e8e8e8` | Dividers |
| `surface` | `#fafafa` | App and activity surfaces |
| `action` | `#252525` | Primary actions and interactive accents |
| `success` | `oklch(70.4% 0.14 182.503)` | Successful completion |
| `running` | `#39ff14` | Active crawl indicator |
| `danger` | `#c5442d` | Errors and destructive actions |

Forms and the dialog use white surfaces. Warning values use Tailwind amber colours. `animate-arrive` controls the quick-crawl entrance animation.

The results filter uses borderless rounded buttons with a 4px gap (`gap-1`) and no enclosing frame. Inactive buttons have no fill and use `#777` text; only inactive buttons gain a `neutral-100` fill on hover. Selected All uses the same gray with ink text; selected Warnings only uses Tailwind `amber-500` (nearest to `#F59E0B`) with `#422006` text. Selected buttons do not change on hover. Both retain a separate keyboard focus ring.

The results section uses 40px top padding. Its heading sits above a compact `bg-lime-900/25` rounded panel, 75% wide on desktop and full-width on smaller screens. Inside the panel, crawl ID and status share the first row; URL and domain share a wrapping row beneath it, followed by completed crawl metrics in equal-width grid columns. Filters and the results table remain outside the panel.

The results container uses symmetric 40px horizontal gutters on desktop and 24px on smaller screens. The full-width results table gives spare width to Address; metadata columns are content-sized and never wrap. Type has a 90px text area with ellipsis and a full-value tooltip. Metadata columns have 16px gaps, with 24px between Address and Status. Narrow screens use horizontal table scrolling.
