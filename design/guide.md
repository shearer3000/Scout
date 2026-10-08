# Web Runner Design

## Typography

- `type-content`: Geist, 14px (0.875rem), 20px line height. Domains, URLs, labels, buttons, inputs, placeholders, watermarks, and messages.
- `type-meta`: DM Mono, 12px (0.75rem), 16px line height. Job IDs, timestamps, statuses, counts, response types, durations, sizes, keyboard chords, and the results table legend.
- The body defaults to `type-content`. Apply `type-meta` to metadata rather than mixed-content containers.
- Metric labels and section labels are content; metric values are metadata. Keyboard descriptions are content; the keys are metadata.
- Exceptions: `scout` and `Let's go!` use Lora at 26px; `beta` uses DM Mono at 9px.
- Use spacing, colour, and normal/medium weight for hierarchy, not additional text sizes. Icons have independent dimensions.

## Theme Tokens

The theme is defined in `web/views/app.templ`.

| Token | Value | Role |
| --- | --- | --- |
| `font-content` | Geist, sans-serif | Proportional content |
| `font-system` | DM Mono, monospace | System metadata |
| `font-display` | Lora, serif | Brand and quick-crawl heading |
| `ink` | `#202020` | Text |
| `line` | `#e8e8e8` | Dividers |
| `surface` | `#fafafa` | App and activity surfaces |
| `action` | `#252525` | Primary actions and interactive accents |
| `beta` | `#000000` | Beta banner |
| `success` | `oklch(70.4% 0.14 182.503)` | Successful completion |
| `running` | `#39ff14` | Active crawl indicator |
| `danger` | `#c5442d` | Errors and destructive actions |

Forms and the dialog use white surfaces. Warning values use Tailwind amber colours. `animate-arrive` controls the quick-crawl entrance animation.

