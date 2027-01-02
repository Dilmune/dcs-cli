# DCS CLI changes

## 3.13.0 (2027-01-02)

### Changed

- Yes and No prompts mark the selected answer with `›`, not only with color.
- `dcs servers list` shows memory and CPU in full at 80 columns, such as
  `2 GB/1 vCPU`. CSV, JSON and YAML keep the original value.
- `dcs ui` shows status, provider and region on every row in a narrow window,
  and each of them only once on the detail screen.
- The `dcs ui` footer lists only the keys that work on that screen.
- All six areas on the `dcs ui` overview have a description at 80 columns.
- Gray text is easier to read on a dark background.
- The cube on the `dcs ui` welcome screen is redrawn. It looks the same on dark and
  light backgrounds, and no longer breaks into stripes in macOS Terminal.
- Help has bold headings and gray descriptions.
- `dcs logs --follow` lines up its messages and no longer prints internal channel
  names.
- `--debug` also prints the cause of an error.
- Spinners and progress bars wait 150 ms before they appear. Progress bars do
  not write to a pipe or with `--quiet`.

### Fixed

- `dcs logs` and `dcs servers events` show the time and type of each event. Both
  were blank before.
- Errors no longer show names from the code, and say what to do next.
- An upload shows as finished only after the server confirms it.
- If the reply to a change cannot be read, the error says that it may have worked
  and to check first.
- A failed upload or download no longer prints the signed storage link.
- A failed deployment points to its own build logs.
- Answers and menu options that are not selected are readable on dark and light
  backgrounds.

## 3.12.0 (2027-01-01)

### Fixed

- A command given a word it does not use now stops and changes nothing. It used
  to ignore the word and could run on the default or linked server.
- A `.dcs.json` that cannot be read or parsed now stops the command. It used to
  be ignored and the default server was used.
- `DCS_API_KEY` and `DCS_API_URL` are no longer saved to the config file or
  keychain. If an earlier version saved one of them, run `dcs login` again or
  `dcs config set api_url`.
- `dcs status` names the account of the key in use. `dcs config view` no longer
  shows the saved user when `DCS_API_KEY` is set or `DCS_API_URL` points at
  another server.
- `--json` output is no longer mixed with progress and success text, which goes
  to stderr.
- `dcs login` says why it failed, once. Only a rejected key is called rejected.
- `dcs login` refuses to run when `DCS_API_URL` points at a server other than
  the saved one, so a key from one server is never saved next to another.
- Error messages mask `dcs_` API keys, and a suggested command never repeats a
  typed secret.
- An empty word, or one with control characters, gets no suggested command.
- `dcs login` says so when the API URL itself is not valid.

### Changes that can affect scripts

- An argument a command does not use now exits 1.
- A `.dcs.json` that cannot be read or parsed now exits 1.
- `dcs env list` shows `(hidden)` or `(empty)` instead of values, sorted by key.
  Use `--show-values`, `dcs env get` or `--json` to read values.
- With `--json`, success lines are no longer on stdout. A command with no JSON
  result, such as `dcs cron delete`, prints nothing there.
- `dcs logs --follow --json` prints one JSON object per event.
- `dcs config keychain enable` fails when no key is saved, even when
  `DCS_API_KEY` is set.

## 3.11.1 (2026-12-31)

### Fixed

- `dcs firewall add --from` was not applied, so the rule was added for every
  source. The source now reaches the server, and the command prints the source
  that was saved. If the saved rules do not show it, the command exits 1. The
  command warns when a rule that lets every address in still covers the port.
  When the firewall is off, or the server cannot read its rules back, the saved
  source is not confirmed and the command says so. Warnings go to stderr.
- Updating does not change rules that an earlier version added with `--from`.
  `dcs firewall list` shows them with `Anywhere` in the From column. An `allow`
  rule stays open to every address, and a `deny` rule applies to every address,
  until you change it. Edit the rule in the portal and set its source there,
  which keeps its place in the order. If you do not need the rule, remove it
  with `dcs firewall rm <rule-number>`. When the firewall is off the list is
  empty, so check again after you turn it on.
- `dcs cron create --user` was not applied, so the job ran as `dilmune`. It now
  runs as the user given. Jobs created by an earlier version still run as
  `dilmune`. If you passed `--user` for one, edit that job in the portal and
  change its user there.
- `dcs daemon create --user` and `--procs` were not saved. They are saved now.
  Daemon settings do not reach the server yet, so this does not change how a
  daemon runs. Daemons created by an earlier version keep the old values.
- `dcs sites ssl` left the site marked as not renewing its certificate
  automatically. A site that gets HTTPS with this version is marked as renewing.
  Running the command again does not change a site that already has HTTPS.

### Changes that can affect scripts

- The server refuses these from versions before 3.11.1, and changes nothing:
  `dcs firewall add --from`, `dcs cron create` and `dcs daemon create` with a
  `--user` other than `dilmune`, and `dcs daemon create --procs` above 1.
  Update the CLI to use them.
- `dcs sites ssl` prints `HTTPS requested for <domain>` instead of
  `SSL enabled for <domain>`, because the certificate is issued after the
  command returns.
- `dcs firewall add --json` prints the firewall status as JSON, in the shape
  `dcs firewall list --json` uses, instead of a line of text.
- `dcs firewall add --from ""` is refused. It used to add the rule for every
  source.
- A script that already passes `--user` to `dcs cron create` now gets that user,
  `root` included.

### Added

- `dcs software install --with-prerequisites` also installs the software the
  one you asked for needs and the server lacks, first and in order, such as
  Docker before Ollama. Node.js and PHP need a version, so install those
  yourself. When an install is refused for a missing prerequisite that the flag
  can add, the error suggests it.
- The `dcs software install` picker lists Nginx.
- The `dcs servers create --provider` help names `akamai`.

### Security

- The build uses Go 1.26.12 and updates `gorilla/websocket`, which both include
  security fixes. Building from source needs Go 1.26 or newer.

## 3.10.0 (2026-10-19)

### Changes that can affect scripts

- Lookups are stricter. A server, site, database, cron job, daemon, SSH key,
  API key or legacy storage file is found by exact name (case ignored), then
  exact ID, then an ID prefix of at least 8 characters, the short ID the tables
  print. A blank argument is refused before any request, two resources with the
  same name or a prefix that matches several are reported as ambiguous with
  their IDs, and a prefix shorter than 8 characters no longer resolves. Before,
  the first match won, so `dcs servers delete "$SERVER" --force` with the
  variable unset deleted the first server on the account. The lookup now reads
  every page of the list, so resources past the first 25 are found.
- An explicitly empty `--server ""` is refused instead of acting on the linked
  or default server.
- A word a command group does not know exits 1. `dcs servers show x` used to
  print help and exit 0.
- `dcs sites rollback`, `dcs sites logs` and `dcs db restore` take the short
  deployment or backup ID the tables print. `db restore` accepts only a backup
  of the database being restored.

### Added

- `dcs storage download -f, --force` replaces an existing file of the same name.
- `dcs sites rollback -f, --force` skips the confirmation, so a script can run it.

### Security

- `dcs storage download` without `--output` saves into the current directory
  under the last part of the remote name. A stored name such as
  `../../.ssh/authorized_keys` used to be written to that path. Names with no
  usable part, control characters or bidirectional overrides are refused with a
  pointer to `--output`.
- An existing file, folder or link under that name is never replaced unless you
  pass `--force`. The final step is a hard link, which fails if the name exists
  and never follows a symlink. `--output` still replaces the path you give.
- The build uses Go 1.26.9, which fixes nine standard library vulnerabilities
  reached through net/http, net/textproto and crypto/tls.

### Fixes

- `dcs software list` and `dcs servers info` show installed software. The list
  was empty, and `--json` printed `null`, because the CLI read the wrong field.
- `dcs cron list` shows the user and created columns, and `dcs cron history`
  shows real exit codes, or "not recorded".
- A key from `DCS_API_KEY` that the API rejects is reported as such, instead of
  telling you to run `dcs login`.
- Commands with a progress spinner wait for the operation to finish before
  reporting, and return its own error.
- Prompts that cannot run without a terminal name the flag that answers them
  (`--force`, `--server`, `--enable` or `--disable`, `DCS_API_KEY`).
- `sites rollback`, `db restore` and `sites deployments` no longer panic on an
  ID shorter than 8 characters.

### Documentation

- After `brew uninstall dcs`, the README tells Homebrew users to reinstall with
  `brew install dilmune/tap/dcs`, because uninstalling removes the short
  formula name's trust entry.

### Internal

- Command tests no longer read the developer's configuration or reach the
  network.
- `make release-cli` runs the release sequence from the repository, the release
  runbook keeps the Homebrew Core formula ready, and CLI-only customer notes are
  named `cli-vX.Y.Z.md`.

## 3.9.0 (2026-09-24)

### Fixes

- Commands no longer pause for several seconds before printing. Every run used
  to ask the terminal what color its background is, even with `--no-color`,
  `NO_COLOR` or an explicit `--theme`, and a terminal that never answers left
  you waiting out the timeout. Those three now print straight away. Only
  automatic theme detection still asks.

## 3.8.3 (2026-09-22)

### Fixes

- `dcs status` follows `--theme`. It used to match the terminal's background
  whatever you passed.
- `dcs status` and `dcs ui` no longer ask the terminal for its background
  color a second time, which could add several seconds to each run in
  terminals that do not answer.

## 3.8.2 (2026-09-21)

### Workspace refinements

- Reference areas behave the same. Databases and Storage now list every
  subcommand at the first level, the way Operations always did, with the
  parent command's own help first.
- Choosing a server for sites reads as a picker. Its title and description say
  what you are choosing, and each server shows only provider, region and IPv4.
- Long values under a label wrap with a hanging indent, so continuation lines
  sit under the value column instead of returning to the left edge.

## 3.8.1 (2026-09-20)

### One voice in the terminal

Plain commands and the interactive workspace now share one color system,
resolved once per run from your terminal's background or `--theme`. The old
red heading and warm-grey table text are gone; every surface uses the same
accent and the same three greys, and body text always keeps your terminal's
own foreground, so output is readable on light terminals too.

`dcs status` prints the same overview you see in `dcs ui`: your account, then
the six areas with live server, site and database counts. The boxed dashboard
is retired. JSON output is unchanged.

### Details you can feel

- Every status shows a glyph and the word, `● active`, `◐ deploying`,
  `○ off`, `✕ failed`, so `--no-color`, pipes and colorblind readers lose
  nothing.
- Key-value output right-aligns labels and never prints a bare label with an
  empty value. When your account has no display name, the email stands in.
- Tables keep fixed-shape columns like status, region and IPv4 intact and only
  shrink free text, so sizes no longer truncate at 100 columns.
- `dcs --help` groups commands by area: Servers, Sites & deploys, Databases,
  Storage, Access, Operations.
- The workspace waits 150ms before showing a loading indicator, so fast reads
  never flash.

## 3.8.0 (2026-09-19)

### Interactive workspace

Run `dcs ui` to explore servers, sites, databases, storage, access and operations
from a terminal menu. Server and site views use your account's live data. Other
areas provide searchable command references; selecting a reference never runs it.
The workspace is read-only. Use ordinary commands for deployments and changes.

The menu adapts to your terminal and supports light, dim, dark and no-color modes.
The compact Dilmune mark appears on first use; `dcs ui --welcome` shows it again.
Existing scripts do not open the workspace or show its introduction.

### Security

The API client rejects redirects from HTTPS to HTTP, keeping credentials off an
unencrypted connection when an API endpoint redirects.

API keys created with `--expires 30d` or `--expires 90d` now receive the requested
expiry. Invalid durations fail before a key is created. Logout removes a saved
keychain credential instead of allowing the next command to reload it. An API
key supplied through `DCS_API_KEY` must still be unset in your shell.

This does not change existing keys. If you used `--expires` with an older CLI,
review those keys and their expiry dates in the portal.

### Command fixes

- Site and SSH-key creation send the field names required by the current API.
- Dashboard counts, site SSL and Git details, and database backup details display
  the current API values. Existing serialized CLI field names are preserved.
- Database creation accepts the existing `mysql` and `postgres` aliases and sends
  the supported `mysql8` and `postgres16` values.
- `deploy --json` emits JSON without the human-readable deployment preamble.
- Server, site, database, SSH-key and API-key deletion support `--json` and
  `--output json`. Use `--force` to confirm explicitly; success returns the
  resolved resource `id` and `success: true`, without prompts or progress output.
  Success means the API accepted the request, not that asynchronous cleanup has
  finished. Failed requests return a nonzero exit code and no success object.
- Environment commands read the API's `vars` response. Setting or removing a
  variable preserves the other values from that snapshot, and an unreadable
  snapshot stops the update. The API still replaces the full map, so avoid
  simultaneous environment edits from multiple clients.

### Source and builds

The CLI-only source is prepared for publication under MIT, with dependency
notices and checks for source-backed macOS, Linux and Windows builds on AMD64
and ARM64. The Dilmune Cloud backend is not part of this source release.

## 3.7.1

Updated the CLI build toolchain and dependencies. Available from the
[v3.7.1 release](https://github.com/Dilmune/dcs-cli/releases/tag/v3.7.1).

## 3.7.0

- Select named buckets using `dcs storage buckets` and `--bucket` on file commands.
  Existing commands without `--bucket` retain their default-storage behavior.
- Interrupted downloads leave the existing destination file intact.
- Login and `whoami` read the signed-in identity correctly.
- Update notices only recommend newer versions and stay out of structured output.
