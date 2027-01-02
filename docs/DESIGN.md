# CLI design standard

This is the visual and interaction law for every terminal surface the CLI
prints: plain commands, `dcs ui`, errors, prompts. It is set once here and
never re-decided per command. A deviation is a defect, the same as a bug.

Emotional target: calm, dev-native. Influence: macOS Settings and Apple's
receipt emails. Typographic, aligned, one accent for one job, no boxes.

## Tokens

One theme package, `internal/ui/theme.go`, owns every color. `internal/workspace`
imports it and defines nothing of its own except the logo palette. OKLCH only,
converted to sRGB hex at the terminal boundary. No hex literal appears in any
other file.

| Token     | Light               | Dim                  | Dark                 | Job |
|-----------|---------------------|----------------------|----------------------|-----|
| accent    | oklch(.47 .16 35)   | oklch(.435 .17 30)   | oklch(.70 .16 35)    | selection marker, selected label, `$` prompt, section title |
| muted     | oklch(.50 .012 260) | oklch(.44 .015 50)   | oklch(.67 .006 260)  | labels, descriptions, hints, table headers |
| divider   | oklch(.90 .008 80)  | oklch(.84 .025 75)   | oklch(.34 .008 260)  | rules, the pane separator, table header rule |
| success   | oklch(.55 .15 150)  | same                 | oklch(.75 .16 150)   | `●` and word for healthy states |
| warning   | oklch(.60 .14 80)   | same                 | oklch(.80 .15 85)    | `◐` and word for in-progress states |
| danger    | oklch(.55 .20 27)   | same                 | oklch(.68 .19 25)    | `✕` and word for failed states, error prefix |

Muted text keeps at least 4.5:1 contrast on the three backgrounds used for the
release screenshots, and stays grey when a terminal has only 16 colors.

Body text is never styled. It uses the terminal's own foreground so it is
readable on any background. Bold is the only emphasis for titles.

Mode resolution runs once at process start: `--theme` if given, else
background detection, else dark. `NO_COLOR`, `--no-color`, a non-TTY stdout
or `--quiet` produce the same layout with no escape sequences. Layout never
depends on color.

## Layout

- Left margin 2 for plain output, 3 inside the workspace canvas.
- One blank line before a section title, one after. Never two.
- Section titles: bold, terminal foreground. The accent is not a heading color.
- Key-value blocks: label muted, right-aligned in a 12-cell column, two
  spaces, value in terminal foreground. IDs, IPs, timestamps, sizes and counts
  carry no styling. An empty value hides the row; a bare label is never printed.
- Tables: headers uppercase muted, one rule in the divider token, cells in
  terminal foreground, three-cell gutter between columns and none after the last. Columns with a known shape (status,
  region, provider, IPv4, dates) are reserved first; only free-text columns
  shrink, and the ellipsis is `…`, one cell.
- Status cells and status fields always show glyph and word:
  `● active`, `◐ deploying`, `○ off`, `✕ failed`, `· deleted`. Color is
  reinforcement, never the only signal.
- `servers list` writes a size as `2 GB/1 vCPU`. CSV, JSON and YAML keep the
  API's own value.
- Events and logs: time, mark and word, message. The mark follows the end of the
  event type (`✕ failed`, `● completed`, `◐ started`). Any other type keeps its
  own name after `·`. Long messages wrap under the message column, and a pipe
  gets one line per event. In a terminal the word takes at most 18 cells, so
  the message keeps its room. `◐ started` is muted, because it stays in the list
  after the work ends.
- No boxes, borders or banners in command output. The welcome cube in
  `dcs ui --welcome` and the login banner are the only artwork, drawn once. The
  cube is the brand's small mark (`brand/logo/svg/dilmune-mark-small.svg`), drawn
  by hand at 20 by 11 and 16 by 9 cells. Shape and colors are the same in every
  theme. A dark line runs round it and between its pieces.
- The cube uses block characters only (U+2580 to U+259F), which need no extra
  font. A cell holds two colors. The upper color goes in the background,
  because macOS Terminal leaves a gap above an upper block and the color under it
  shows through as stripes. Plain output uses ASCII characters and no line.

## dcs ui

- A fact appears once per screen. Status, provider and region sit under the
  title, so the detail block does not repeat them.
- Below 82 columns each row of a live list shows its status, provider and region.
  From 82 columns the right pane shows them for the selected row.
- The overview shows all six descriptions whenever they fit beside the menu.
- The footer lists only keys that do something on that screen. It adds
  `PgUp/PgDn` when the content scrolls, and drops `find`, `refresh` and `scroll`
  first when the window is narrow.

## Prompts and errors

- The selected answer carries `›` as well as color. No is the default. Answers
  and options that are not selected use the terminal's own text color, with no
  background.
- An error prints once: what happened, then the next step. Names from the code
  never show. Signed links and raw replies from storage never show either.
  `--debug` prints the cause.
- After a change, an unreadable reply says that it may have worked. It never says
  to try again.

## dcs status

Prints the workspace overview, static: brand line, account line, then the
six areas with their live counts in the same typography as `dcs ui`. The
account line names the account of the key in use, or `Account unknown`. With
`DCS_API_KEY` set it ends in ` · key from DCS_API_KEY`, and a long name is cut
before that suffix. The JSON shape is unchanged.

## Help

`dcs --help` groups commands into the workspace's six areas with Cobra
command groups, in this order: Servers, Sites & deploys, Databases, Storage,
Access, Operations. `completion`, `docs`, `help` and `version` sit last under
Operations. Headings are bold, with no colon. Descriptions of commands and flags are muted.

## Motion and timing

- Any loading indicator appears only after 150ms. A fast read never flashes.
- Spinner frame interval 80ms. A progress bar redraws at most that often, and
  only when the percent changes.
- No spinner or bar in a pipe or with `--quiet`. An upload counts as done only
  after the server confirms it, so the bar stops at 99% until then.
- Cursor movement and view changes have no animation.
- Nothing blinks.

## Account

When the API returns no display name, the name field falls back to the
email and the separate email row is omitted.

## Verification

A change to any of this ships only with:

1. Ghostty screenshots in dark, light and dim at 80 and 120 columns for
   `status`, `servers list`, `servers info`, `whoami`, `--help` and the
   workspace overview, servers list and one detail.
2. `--no-color` output read as text: same layout, zero escape sequences.
3. `--json` output for every changed command byte-identical to the previous
   release.
4. Pass signal: every surface uses exactly the tokens above and nothing else.
   A grep for `#[0-9a-fA-F]{6}` outside `theme.go` and the logo returns nothing.

Two scripts produce this evidence. `scripts/verify-terminal.sh <dcs-binary>
<out-dir>` writes the item 1 screenshots (macOS, Ghostty, tmux). It quits
Ghostty after every capture, so run it from another terminal such as
Terminal.app with Ghostty closed. `scripts/verify-output.sh <new-binary>
[<baseline-binary>]` checks items 2 to 4 and prints PASS or FAIL per check;
it runs only read-only commands.
