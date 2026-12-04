# attendant-dashboard

A Copilot CLI canvas extension that visualizes local GitHub Copilot usage in the
GitHub Copilot app's side panel. It runs `gh copilot-attendant <session|vscode> stats --format json`
and renders the result as an interactive dashboard.

## Requirements

- The `gh` CLI with the `copilot-attendant` extension installed, **or** Go and a
  `gh-copilot-attendant` checkout to build the binary from (used automatically when the gh
  extension is not installed; see [Runner resolution](#runner-resolution)).

## Usage

Ask the agent to open the dashboard, for example:

```text
Open the Copilot attendant dashboard for all sessions in the last 7 days
Show VS Code Copilot usage for this worktree in the attendant dashboard
```

The agent opens it via `open_canvas` with `canvasId: "copilot-attendant-dashboard"` and an optional
input (all fields are optional):

| Field     | Type     | Description                                                                                     |
| --------- | -------- | ----------------------------------------------------------------------------------------------- |
| `profile` | `string` | Name the last query is remembered under for the current working directory (default `default`).  |
| `query`   | `object` | Partial query applied on open; see [Query](#query).                                             |
| `runner`  | `string` | `auto` (default), `gh` (installed gh extension only), or `source` (build from a checkout).      |
| `source`  | `string` | Tab to show first: `session` (Copilot CLI) or `vscode` (VS Code Copilot Chat).                  |

### Query

| Field | Type | Default | CLI flag |
| --- | --- | --- | --- |
| `filters` | `object` | none | Filter groups listed below |
| `fusionOnly` | `boolean` | `false` | Locally show only explicitly Fusion-tagged usage records on the Copilot CLI tab; no CLI flag |
| `path` | `string` | empty | `--cwd` when `scope` is `cwd`, `--worktree` when `scope` is `worktree` |
| `period` | `string` | `30d` | `--period` (mutually exclusive with `since`) |
| `scope` | `string` | `worktree` | `worktree` (current git worktree), `all` (`--all`), or `cwd` |
| `session` | `string` | empty | `--session` |
| `since` | `string` | empty | `--since` |
| `source` | `string` | `session` | `session stats` or `vscode stats` |
| `top` | `integer` | `20` | `--top` (`0` keeps every entry) |
| `until` | `string` | empty | `--until` |

The `session` filters are `operation`, `agentMode` (`--agent-mode`),
`permissionMode` (`--permission-mode`), `result`, `commandAccess`
(`--command-access`), `kind`, `command`, `path`, `url`,
`decisionSource` (`--decision-source`), and `sandbox` (`applied`, `not-applied`,
or `unknown`). The `vscode` filters are `tool`, `model`, `agent`, and `sandbox`;
the VS Code `sandbox` filter restricts only the sandbox statistics.

The `path` and `url` session filters and all `vscode` filters are regular
expressions in Go's RE2 syntax. Constructs RE2 does not support, such as
lookaround and backreferences, are rejected before the command runs.
Agent and permission modes are matched exactly, including case and surrounding
spaces; `unknown` selects requests with missing or invalid modes. Values within
a filter are alternatives; different filters are combined.
VS Code Agent filters are evaluated locally with the bundled RE2JS matcher. No npm install
is required to run the canvas.

## Dashboard

- **Daily usage** — the normal CLI and VS Code tabs show line charts of AIU, input-plus-output
  tokens, API requests, and sessions with usage by collector-host local date.
  Total and model lines share a scale with a vertical axis of rounded ticks
  and have distinct colors; the total is dashed. Point values appear on hover
  and focus rather than above points. Select a model to highlight it, or open
  Values by date for all
  values. Model session counts may overlap. VS Code counts
  distinct parent chats with matching model requests, while CLI counts sessions
  with recorded usage updates. Chart labels show month and day; hover and focus
  descriptions and Values by date retain the year. Only dates with recorded
  usage appear, equally spaced; lines join consecutive displayed dates, not
  necessarily consecutive calendar days. Unavailable values break the line.
  Incomplete values are marked and uncertain zeroes show `n/a`. CLI snapshot
  deltas may include usage from earlier dates. The charts follow the current
  scope and time window; CLI Agent mode selects sessions over the full window,
  and VS Code Agent filters use cached log details. Top does not truncate chart
  data. Fusion-only does not include daily charts. Older collectors display an
  unavailable message; update the CLI or use an up-to-date `source` runner.
- **Tabs** — switch between Copilot CLI permission statistics and VS Code Copilot Chat usage.
  Each tab keeps its own result; switching only re-runs a tab whose result no longer matches
  the query.
  The VS Code tab always shows a warning that it reads Copilot Chat debug logs from the
  Local harness, including while loading or when no data is available. Locally recorded
  VS Code Copilot harness (Agent Host) sessions use CLI-format logs and are included in
  the Copilot CLI tab. The distinction follows the selected
  [agent harness](https://code.visualstudio.com/docs/agents/run/agent-harnesses),
  not the VS Code version.
- **Query bar and filters** — scope, time window, session ID, top N, and the source-specific
  repeatable filters. Filter values appear as removable chips.
  VS Code Agent and Top changes are applied to the cached dataset without executing gh.
  Initial loading, explicit Refresh, and scope/time/session/tool/model changes fetch new
  untruncated log details using `--include-log-stats`. Top is applied after local filtering.
  The last data-fetch time is retained while local filters change; Refresh reads new logs.
  An unsupported CLI reports an error rather than falling back to per-click commands.
  Result and command-access filters require a CLI version that supports
  `--result` and `--command-access`; update it or choose the `source` runner.
  Display, `get_data`, `get_summary`, and Ask agent share the same projected results.
  The footer shows an equivalent CLI command; its tooltip and summary `fetchCommand`
  identify the actual data-fetch command for VS Code local filtering.
- **Calendar periods** — Period includes **This month** (month start to now) and
  **Last month** (previous month start up to, but excluding, this month start).
  Boundaries use the browser's local time zone and populate Since/Until as exact
  timestamps. Apply submits these concrete dates; saved queries keep those dates,
  rather than advancing automatically next month. Editing either bound returns
  the calendar selection to None. Selecting a rolling period clears both bounds;
  selecting None preserves them.
- **Session activity** — the normal Copilot CLI view shows distinct sessions
  with recorded events for each date and hour in the CLI host's local time zone.
  The panel appears last and can be collapsed using its heading. It starts
  expanded and keeps its disclosure state across dashboard updates.
  Multiple events from one session count once per cell; repeated clock hours are
  combined. This is not a duration or continuous-activity estimate. Session,
  directory, and time bounds apply. With Agent mode alone, cells count matching
  `permission.requested` events by their request timestamp. With Sandbox, cells
  count completed executions in the selected states by their completion time;
  unfinished calls are excluded and missing outcomes are `unknown`. If both
  filters are selected, an execution must link to a permission request with a
  selected Agent mode. The request itself may be outside the time window.
  Other permission filters and Top do not affect the heatmap.
  Navigate the entire range in 30-day pages and scroll horizontally for all
  hours. Zero means no matching event was recorded as of the scan, `*` marks a
  partially selected hour, `–` marks an hour outside the time window, and `×` marks a
  nonexistent local hour. Total and Average rows summarize each hour for the
  displayed page. Totals add daily counts, so the same session can be counted
  on multiple days. Averages include zeros and partial hours once per covered
  day; outside and nonexistent hours are excluded. An asterisk in a summary
  means it includes partial hours. Footer cell colors use the heatmap scale and
  are relative to the highest value in each summary row. Untimed and malformed
  events are reported as coverage gaps across the scoped logs. Future timestamps
  can extend the range; the scan time is not an implicit upper bound. Older or
  mismatched CLI payloads need an updated CLI or the `source` runner. VS Code and
  Fusion-only views do not show this panel.
  `get_data` includes the versioned aggregate; `get_summary` and Ask agent
  include at most ten recent dates with recorded events and report omissions.
- **Fusion usage only** — the Copilot CLI filter projects only explicitly
  Fusion-tagged usage records, not all usage in sessions that used Fusion.
  Permission statistics, user questions, resolution events, planned phases, and
  checkpoint-only usage are excluded. Existing permission filters are retained
  but inactive, and are restored when the switch is turned off. The switch has
  no effect on the VS Code tab. The filtered view groups records by model,
  workspace, agent role, and Fusion phase, with usage-only session counts.
  Records without timestamps are excluded when a time window is selected.
  Missing models or workspaces remain unknown; roles come from request
  provenance, not Fusion phase roles; missing agent provenance remains unknown.
  `≥` marks a recorded subtotal and `–`
  means unavailable, not zero. Metric coverage reports complete, observed, and
  excluded records. Premium requests sum cost multipliers for user or
  unspecified initiators, following the shared collector; other initiators are
  excluded. Unit costs are shown only when their inputs are
  complete, and use usage records rather than distinct API calls.
  Model and workspace share bars compare recorded AIU subtotals for listed
  groups; missing AIU is excluded, so incomplete coverage can affect proportions.
  The cards and Models, Workspaces, and Agent usage tables follow the normal
  view's order and notation where comparable, while keeping usage records
  distinct from API requests. Cache read, cache write, and uncached input
  totals appear in both views. Fusion model and workspace token bars require
  complete prompt, cache read, cache write, uncached input, and output totals,
  with prompt equal to the sum of its components. Cache hit requires complete
  prompt and cache-read totals and a valid nonzero denominator; otherwise it is
  unavailable.
  Token counts use the same compact notation as the normal view. Hover over
  a token total for its exact recorded count and coverage. Partial token,
  AIU, and API-time subtotals are formatted without overstating their `≥` values.
  Top limits each breakdown independently, not totals. Models use the same
  unit selector and cost comparison bars as the normal view: per session,
  per usage record (default), or per 1M tokens. Click a heading to sort the
  selected rows; Top selects models by recorded AIU before local sorting.
  Model unit and sort preferences persist independently of the normal view.
  Workspaces use the same unit selector and cost comparison bars as Models:
  per session, per usage record, or per 1M tokens. Their unit and sort
  preferences are stored independently from Models and the normal view;
  sorting applies to the groups selected by Top. A matching
  cached result is projected immediately without running gh;
  Refresh and scope/time/session/Top changes fetch again. Display, `get_data`,
  `get_summary`, and Ask agent use the same projection. An older or unsupported
  CLI reports an explicit error; update it or use the `source` runner. The
  footer shows the unfiltered data-fetch command, not an equivalent filtered CLI
  command.
- **Panel Clear** — filterable panel headers clear only their corresponding
  filter group: VS Code Models (including model shares), Tools, and Subagents;
  CLI Results, Decision sources, Command access, Tool kinds, Commands, Paths,
  and URLs. Workspaces, workspace shares, and Working directories clear
  directory scope to all workspaces. Other filters, period/time bounds, session,
  Top, and display preferences remain unchanged. Clear is disabled without an
  active matching condition, including panels with no rows. Clear remains
  available when its panel is collapsed and does not toggle the panel.
  CLI model, role, and Fusion panels do not have Clear buttons because those
  axes are not filters.
- **Usage panel order** — views show the model AIU share, Models table,
  workspace AIU share, then the Workspaces table, when data is available.
  Copilot Fusion appears immediately before Models in the normal CLI and
  Fusion-only views. In the normal CLI view, User questions and Agent usage
  follow the Workspaces table. Fusion-only excludes user questions and
  permissions. CLI, Fusion-only, and VS Code summary cards use the same compact,
  responsive, equal-width layout and start with sessions, AIU, and a request or
  record count. Usage card titles stay on one line; other content may wrap.
  Within each card row, title height grows only when a title wraps; titles
  bottom-align and values stay aligned without extra space for single-line rows.
  Count semantics remain source-specific.
  Table column headings can wrap to two lines to reduce horizontal scrolling.
  Panels use the same bordered style as the other panels.
- **Collapsible categories and panels** — the dashboard groups panels into
  categories whose headings toggle them: Usage, Permissions, and Session
  activity in the normal CLI view; Fusion usage in the Fusion-only view; and
  Usage and Tools (Tools and Subagents) on the VS Code tab. The Permissions
  category groups the Summary (permission cards, decision legend, and response
  wait), Agent modes, Results, Decision sources, Read-only vs
  read-write, Tool kinds, Commands, Paths, URLs, and Working directories panels.
  Each panel, including Models, Workspaces, and Copilot Fusion, can also be
  toggled independently. Categories and panels start expanded, except Daily
  usage, which starts collapsed; all retain their
  state across dashboard updates and view changes. CLI and VS Code panels keep
  separate states; matching CLI panels share state with the Fusion-only view.
  Option-clicking any category or panel heading expands all included
  disclosures when any are collapsed, or collapses all when they are already
  expanded. The Usage and Permissions categories are excluded; their inner
  panels are still included.
- **Hook activity** — placed directly above Session activity in the normal CLI
  view, it shows recorded allow and deny decisions, output and processing states,
  and coverage gaps. Separate allow and deny graphs show each tool's share of
  all recorded decisions of that type; decisions omitted by Top appear as
  Other. Tool and target detail tables start collapsed and retain their state
  across updates and view changes. Targets are shown as text; truncated
  targets end with `…`, and older records show `<not recorded>`. These are not
  permission requests or proof the CLI accepted an output. Session/directory
  scope and hook record-time bounds apply; permission filters do not. Older
  no-decision records are excluded without changing the log. Top limits each
  tool breakdown and target rows. Missing, unmatched, ambiguous, unscopable, and
  unavailable attribution counts cover the whole selected time window and are
  included in totals only when all directories and sessions are selected.
  Malformed and unsupported records are counted across the file. Missing,
  unreadable, unsupported, or partially read logs cannot establish that no hooks
  ran. `get_data`, `get_summary`, and Ask agent use the same aggregate;
  summaries cap each tool and target list at ten and report unlisted decision
  counts. An older CLI without tool breakdowns requires an update or the
  `source` runner; Fusion-only and VS Code views exclude the panel.
- **Agent modes** — the normal CLI permission view groups requests and their
  approval, location-approval, denial, and unresolved outcomes by the mode
  recorded at permission evaluation. This is separate from main/subagent
  usage roles and session-wide settings.
  Missing modes appear as `unknown`; unlogged requests cannot be reconstructed.
  Click a mode to filter permission statistics, or use Clear to remove only
  the mode filter. Other permission filters and Top apply. Usage is limited to
  sessions with a matching request; the Usage hint notes CLI results that do
  not confirm this. Fusion and user-question statistics are not filtered by
  mode.
  Display, `get_data`, `get_summary`, and Ask agent share the breakdown.
  Older `gh copilot-attendant` builds without `ByAgentMode` omit the panel.
  Older Copilot CLI logs without modes contribute to `unknown` in
  supported builds. If the selected CLI does not support `--agent-mode`,
  `--result`, or `--command-access`, update it or choose an up-to-date source
  runner. Reload the dashboard extension if a previously running provider
  does not yet support the filter.
  Fusion-only excludes this permission breakdown and preserves the filter
  for the normal view.
  Click a Results row to filter by that exact recorded result, or a
  Read-only/read-write row to select requests containing commands with that
  access attribute. Mixed requests can match both command-access values.
  Operation remains a separate request-level classification filter. These
  permission filters do not affect usage totals.
- **Permission modes** — the normal CLI permission view groups requests by the
  `permissionMode` recorded when evaluation began. Missing or invalid values are
  `unknown`; the mode is not inferred from defaults or assessment events.
  Click `assisted` and select `human_response` in Decision sources to filter
  human decisions while Assisted Permissions was enabled. Human decisions
  include denials; select `approved` in Results and `shell` in Tool kinds to
  narrow to approved shell requests. Results match exactly, so other approved
  variants require separate selections. Assisted mode does not prove that a
  safety review ran. Command rows contain identifiers counted once per request,
  not full command lines or execution history.
  Clear removes only the permission-mode filter. Permission mode does not
  restrict usage, session activity, Fusion, sandbox execution, or user-question
  statistics. Display, `get_data`, `get_summary`, and Ask agent share the
  breakdown. Older CLI results omit the panel; an unsupported
  `--permission-mode` requires an updated CLI or the `source` runner.
- **Sandbox** — the Copilot CLI tab shows a Sandbox (requests) breakdown in the
  Permissions panel and a Sandbox panel counting tool executions by their
  recorded `sandboxApplied` outcome; the VS Code tab shows terminal calls by
  `isSandboxWrapped`. Click a state to filter. `unknown` means no outcome was
  recorded. If the selected CLI does not support `--sandbox`, update it or
  choose the `source` runner.
- **Copilot CLI usage** — AIU, premium requests, prompt/output tokens, cache
  read/write, uncached input, cache hit rate, API requests, and API time,
  including unfinished sessions. Across CLI and VS Code, AIU totals and unit
  costs always show two decimal places (for example `1.00`); positive values
  below 0.01 display as `<0.01`. Daily usage axis ticks stay compact. Normal and Fusion-only cards use the same order but retain their
  different request/record counting semantics. The normal collector does not
  expose per-metric record coverage, so its aggregate totals do not imply
  Fusion-level completeness. Request usage records and cumulative
  checkpoints/shutdown snapshots are combined without double counting.
  Refresh reads the latest recorded totals; logs are not continuously polled.
  Incomplete model/request/token breakdowns are noted explicitly. Agent mode
  filters limit usage, workspace, model, and agent usage to sessions with a
  matching permission request, counting all usage of those sessions; other
  permission filters do not apply to usage totals. With Fusion-capable CLI builds, time bounds
  select recorded usage updates; cumulative snapshots are differenced against
  earlier recorded totals and may include usage before the selected period.
- **Copilot CLI agent usage** — an Agent usage table separates main, subagent,
  and unknown sessions, requests, premium requests, AIU, and tokens using
  recorded request metadata, not model names. Unknown includes
  older/unattributed snapshot usage. In incomplete breakdowns, request/token
  subtotals are marked with `≥`; `–` means unavailable, not zero usage.
  Normal-view per-session, per-request, and per-1M-token AIU costs require
  available row inputs and no reported incomplete session breakdowns; this is
  not per-record coverage. Fusion-only costs require complete record coverage.
  The Fusion-only model and agent tables also show recorded API time; the normal
  model and agent tables omit it because comparable per-record time coverage is
  unavailable. Click any column heading to sort and click again to reverse. The
  normal view defaults to role ascending and is not limited by Top. The
  Fusion-only view defaults to recorded AIU descending; Top selects role
  groups by recorded AIU before local sorting, so set Top to 0 for all groups.
  Unavailable values sort last in either direction, and partial values sort by
  their recorded subtotal. Preferences persist across reloads and are
  independent for the normal and Fusion-only views.
- **Copilot Fusion** — resolved turns are grouped by recorded pattern, and
  usage records by pattern, phase, role, and usage model. Distinct turn and
  phase counts require their recorded IDs; phase counts require both a Fusion
  ID and a phase ID. A turn or phase may appear in multiple rows. AIU is a
  subtotal from request records, with coverage shown: `≥` marks a partial
  subtotal and `–` means no record reported AIU. Checkpoint-only usage and
  planned phases are not attributed. Missing Fusion metadata does not prove
  that Fusion was not used. Click any Phase usage column heading to sort, and
  click again to reverse the order. The default is record count descending;
  AIU coverage sorts by the fraction of records reporting AIU. Unavailable AIU
  and undefined coverage sort last in either direction. Sorting applies only
  to the rows selected by Top, which ranks phase groups by record count; set
  Top to 0 for all groups. The sort preference is shared by the normal and
  Fusion-only views and persists across reloads. Time bounds select resolution
  and usage timestamps separately; permission filters do not apply, and Top
  limits rows but not totals. The same information is available to `get_data`, `get_summary`, and
  Ask agent. Older CLI builds without `Fusion` omit the panel; use an updated
  CLI or the `source` runner to view it. Active sessions may change while
  scanning, so shared and Fusion totals are not an atomic snapshot.
- **Copilot CLI user questions** — the User questions panel reports `ask_user` counts
  and answered/cancelled/failed/unresolved/unknown outcomes. Total, average, and maximum
  answer wait use only answered pairs with valid timestamps; missing timing is noted.
  Without timed answers, average/maximum show a dash. Time bounds select question
  starts; completions after the upper bound still resolve them. Directory/session scope
  applies, but permission filters and Top do not. Elapsed tool time includes UI/transport
  overhead and sums overlapping intervals, not unique wall-clock idle time.
  Question and answer text is not exported. Older CLI payloads without `AskUser` omit
  this panel. Display, summaries, and Ask agent receive the same question metrics.
- **Copilot CLI models** — when `ByModelUsage` is available, an AIU share bar and a sortable
  Models table with sessions, API requests, premium requests, AIU, token breakdown, cache hit
  rate, and AIU per session, per API request, or per 1M tokens. Prompt tokens include uncached input,
  cache reads, and cache writes; output tokens are also included in the per-1M-token unit.
  Recorded `modelMetrics` and request usage are counted; checkpoints may contribute to
  overall usage without a model breakdown. Shares cover listed models, not all session usage;
  a session using multiple models counts under each model. Model names are not filters:
  the CLI does not support `session stats --model`.
- **Copilot CLI permissions** — sessions, permission requests, and approved/denied/unresolved totals, with
  stacked bars per result, decision source (when the CLI reports it), read-only/read-write,
  tool kind, command, path, URL, and working directory. Click an Agent mode,
  decision source, tool kind, command, path, or URL entry to add it as a
  filter, or a working directory to scope to it.
  The same panel shows human permission response wait (total/average/maximum) from
  paired request/completion timestamps. Only `human_response` decisions contribute;
  other and unknown-source decision timing stays separate. Completed/timed/untimed
  counts expose coverage; missing/negative timing and unresolved requests have no inferred
  duration. All permission filters and request start-time bounds apply; Top does not.
  UI/transport overhead is included, and overlapping waits are summed, not unique idle
  time. Older payloads without `PermissionWait` omit these metrics. Display, summaries,
  and Ask agent agree. VS Code Local harness debug logs do not independently identify
  ordinary permission request/response waits, so tool duration is not used as a substitute.
- **VS Code user questions** — the User questions panel reports completed
  `vscode_askQuestions` calls (`UserQuestions` in JSON) and answered/skipped/cancelled/
  failed/unknown outcomes. Each multi-question batch shares one interval and counts once;
  partially skipped batches with an answer count as answered. Valid answered tool
  durations contribute to total/average/maximum wait, including UI/transport overhead.
  Missing duration is noted, and average/maximum are unavailable without timed answers.
  In-flight questions cannot be reconstructed from these completed-call logs.
  Directory/session/agent/tool filters and call start-time bounds apply; model filters
  and Top do not. Agent changes project per-log question metrics locally without gh,
  deduplicating shared logs and counting each parent chat once. Display, summaries,
  and Ask agent agree. Older datasets without question metrics omit the panel.
- **VS Code** — sessions, turns, LLM requests, tool calls, token and AIU totals, a usage share
  bar per model, model token breakdown (cached / uncached input / output) with a unit-cost
  column (AIU per session, per request, or per 1M tokens), tool calls with error rates and durations,
  subagents, and workspaces. Referenced subagent logs contribute their model usage and
  activity to the parent workspace; sessions count parent chats, not child logs.
  Clicking a Subagents entry scopes models, AIU, tokens, tool calls, turns, and workspace
  totals to that subagent's own logs. Main-agent and differently named descendant usage
  is excluded; multiple Agent filters match any selected name. Removing the Agent filter
  restores the unfiltered agent scope, while other filters remain in effect. Tool and
  model filters apply independently inside the selected scope. Missing child logs produce
  warnings without dropping recorded matching invocations.
  When the CLI reports per-workspace
  usage, workspaces also get an AIU share bar and a table of sessions, AIU (total and per
  turn), and token breakdown. Click an entry to filter or scope.
- **Model comparison** — in the normal view on either tab, click any Models column heading to sort and click
  again to reverse the order. Numeric columns start descending, model names ascending;
  undefined ratios stay last. Sorting applies to listed models only (set Top to 0 to
  include all models). Unit and sort preferences are independent for each tab.
  Both tabs offer Session, Request (default), and 1M tokens as unit-cost denominators.
  AIU per session uses each model's recorded `Sessions` count, not the overall session
  count. Missing session counts or zero denominators show a dash; missing counts also
  display an explanation. Current VS Code statistics do not report model session counts.
- **Workspace comparison** — in the normal view, both tabs use the Workspaces title and compare AIU per session,
  per API request, or per 1M tokens (default: session), with the same unit controls and
  comparison bars as Models. CLI request counts come from `ByCWDUsage.Requests`, not
  permission requests or premium requests; VS Code uses `ByWorkspace.LLMRequests` and
  `ByWorkspace.Sessions`. Token units use prompt plus output, with the same cache accounting
  as Models. Missing counts and zero denominators show a dash, not zero cost.
  Click any metric column heading to sort and click again to reverse; the default is AIU
  descending. Unknown values stay last. Sorting covers listed workspaces only (set Top to 0
  to include all). Each tab's Workspaces preferences are independent of Models.
  Older CLI builds without workspace usage retain the VS Code activity-only table.
- **Ask agent** — preset prompts (summarize, suggest allow rules, tool health, token cost) and a
  free-text box; the current tab's data is sent to the agent as delimited, untrusted JSON.
  Asking is only available once the current tab has a successful result for the current query.
  The permission-suggestion preset is unavailable in Fusion-only mode.
- The footer shows the `gh copilot-attendant` command for the current query, with each argument
  quoted for a POSIX shell (not PowerShell or `cmd.exe`) so it can be copied and pasted safely.

## Actions

| Action | Description |
| --- | --- |
| `get_data` | Return the current filtered JSON result. |
| `get_summary` | Summarize the current result without re-running it. |
| `refresh` | Optionally patch the query and return a summary. |
| `reset_query` | Reset the query to its defaults and refresh. |

`get_data` excludes raw log details. `refresh` fetches by default
(`force: true`); `force: false` reuses matching results and locally projects
VS Code Agent/Top or Copilot CLI `fusionOnly` changes.

## Storage

The last query is saved per working directory and profile in
`$COPILOT_HOME/extension-data/attendant-dashboard/queries.json` (`$COPILOT_HOME` defaults
to `~/.copilot`). It is kept outside the installed extension directory so that
`gh copilot-attendant copilot extension update` and `uninstall` do not discard it. Results are
not persisted; VS Code details stay in memory until a data refresh or extension restart.
The normalized dataset contains no raw events, tool inputs, or conversation content.

## Runner resolution

With `runner: "auto"`, `$COPILOT_ATTENDANT_BIN` is executed when set; otherwise the installed
`gh copilot-attendant` is used. Only when gh reports that the extension is not installed (or `gh`
is missing) is the binary built with `go build` into a temporary directory. `runner: "source"`
always builds. On macOS, source builds also search the standard Homebrew and Go installation
directories after the inherited `PATH`.

The binary is built from the first `gh-copilot-attendant` checkout (a directory whose `go.mod`
declares `github.com/srz-zumix/gh-copilot-attendant`) found in this order:

1. The repository containing the extension, when it is loaded from that repository's
   `.github/extensions/attendant-dashboard`.
2. The session's working directory, then each of its parent directories.

A user-scoped install (`$COPILOT_HOME/extensions/attendant-dashboard`) does not include the
sources, so building from source requires the session to run inside a checkout. The checkout is
built and executed as is, so only run the dashboard from checkouts you trust.

## Security

The dashboard server binds to `127.0.0.1` on an ephemeral port. API requests must carry a
per-instance token embedded in the page, a matching `Host` header, and (when sent) a matching
`Origin`. The page that carries the token is served only at an unguessable per-instance URL
handed to the canvas; `/` and `/index.html` return 404. Commands are spawned without a shell, and every value is passed as a single
`--flag=value` argument.

## Development

```sh
node --test .github/extensions/attendant-dashboard/test/*.test.mjs
```

To regenerate the standalone matcher and its license from the pinned dependency, run
these commands from the repository root:

```sh
npm ci
npm run vendor:canvas
```
