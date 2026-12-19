---
name: gh-copilot-attendant
description: Use gh-copilot-attendant to inspect Copilot activity and AI credit usage and budgets, generate usage reports, manage its dashboard, or view and update Copilot code review policies and organization runners, or configure a Copilot CLI permission hook.
allowed-tools: Bash(git status:*), Bash(git branch --show-current:*), Bash(gh copilot-attendant skills:*), Bash(gh copilot-attendant billing ai-credit:*), Bash(gh copilot-attendant billing budget:*), Bash(gh copilot-attendant copilot extension:*), Bash(gh copilot-attendant copilot settings policy view:*), Bash(gh copilot-attendant copilot settings policy set:*), Bash(gh copilot-attendant copilot settings runner view:*), Bash(gh copilot-attendant copilot settings runner set:*), Bash(gh copilot-attendant hook install:*), Bash(gh copilot-attendant hook status:*), Bash(gh copilot-attendant hook permission-request:*), Bash(gh copilot-attendant hook pre-tool-use:*), Bash(gh copilot-attendant metrics report:*), Bash(gh copilot-attendant session stats:*), Bash(gh copilot-attendant vscode stats:*)
---

# gh-copilot-attendant

Use `gh-copilot-attendant` to inspect local Copilot usage, explore the interactive
dashboard, generate shareable metrics reports, and manage Copilot code review
policies and organization runners.
The [README](../../README.md) provides the overview and quick start; the
[usage guide](../../docs/usage.md) contains detailed commands, defaults, and
accounting semantics.

## Commands

Use `--format markdown` for Markdown tables from `billing ai-credit`,
`billing budget`, `copilot settings policy view`, `copilot settings runner view`
and `set`, `session stats`, and `vscode stats`. `--jq` and `--template` require
`--format json`.

### billing ai-credit / budget

`billing ai-credit` shows AI credit usage of an organization (`--org`),
enterprise (`--enterprise`), or personal account (`--user`); without a
target flag, the current repository owner is used as the organization, then
retried as a user on 404 (user usage needs the token's `user` scope). It
covers the current month by default, or `--year`, `--month`, and `--day`.
Narrow it with `--model`, `--product`, and `--filter-user`; `--organization`
and `--cost-center` require `--enterprise`. `--filter-user` and
`--organization` cannot be combined. `--group-by model|product|sku` groups
usage lines and sorts groups by net amount. The table's `GROSS %` column
shows each row's gross amount as a share of the total gross amount after
filters; it is `n/a` when that total is not positive.
`billing budget` lists every configured organization or enterprise budget with
its consumed and remaining amounts; use `--sku ai_credits` for AI credit
budgets. Amounts are in USD (1 AI credit = $0.01). Budgets are spending limits,
not the included allowance; no API reports the included allowance or its
remaining amount. Both commands are read-only and accept `--format json`,
`--jq`, and `--template`. See the
[usage guide](../../docs/usage.md#billing-ai-credit).

### copilot extension install / update / uninstall / list / status

Manages the bundled Copilot CLI canvas extension (`attendant-dashboard`). See the
[usage guide](../../docs/usage.md#copilot-extension-install) for the full flag reference.

### copilot instructions split-git-reads

Use `enable` to ask Copilot CLI to run independent read-only `git status` and
`git diff` calls separately from writes across all repositories. The command
adds one user-level instruction file under `$COPILOT_HOME` (default
`~/.copilot`) without changing permissions or hooks. Use `status` to check
whether the file is installed, `disable` to remove the unmodified managed file,
or `print` to get the text for the Copilot app's App instructions. Start a new
CLI session or exit and resume to load changes. See the
[usage guide](../../docs/usage.md#copilot-instructions-split-git-reads).

### copilot settings policy view / set

Views or updates organization and enterprise code review policies. Select an
organization with `--org` or the owner of `--repo`; policy commands also accept
`--enterprise`. With no selector, the current repository owner is used. The
`set` command changes live policy; use it only when requested. Enterprise
propagation is asynchronous, and an enterprise-managed organization can return
a 409 conflict.

### copilot settings runner view / set

Views the effective organization code review runner or sets its configuration.
The coding agent runner is inherited until a code review-specific configuration
is set. Use `--type standard|labeled`, with labels and/or a group for labeled
runners. Omit `--allow-repository-customization` to retain its effective value.
`set` changes live settings; use it only when requested. The settings APIs
require suitable owner or enterprise permissions and classic PAT/OAuth scopes;
GitHub App tokens and fine-grained PATs are unsupported. For exact permissions,
states, output flags, and inheritance, consult the
[usage guide](../../docs/usage.md#copilot-settings-policy-set).

### hook

`hook install` writes `$COPILOT_HOME/hooks/gh-copilot-attendant.json` (default
`~/.copilot/hooks/`). By default it selects all-rules `preToolUse` for the gh,
Git read, or shell display preset, scoped, or supported read-tool rules, and `permissionRequest`
otherwise. The selected mode is fixed at installation; `hook status` warns when
rules require reinstallation. Existing hook files require `--force`. Explicit
`hook install --scoped-tools` selects strict scoped `preToolUse`; explicit
`--scoped-tools=false` selects `permissionRequest`. Some CLI
versions suppress scoped approvals if any other `permissionRequest` hook is
registered. These commands read hook payloads from stdin and print
`{"behavior":"allow"}`, `{"behavior":"deny",...}`, or nothing (normal
permission flow), with `permissionDecision` fields for `pre-tool-use`, using
`hooks.permissionRequest.allow|deny.commands|tools`,
`hooks.permissionRequest.allow.ghRead`,
`hooks.permissionRequest.allow.gitRead`,
`hooks.permissionRequest.allow.shellDisplay`, and
`hooks.permissionRequest.environmentAssignments` in
`~/.config/gh-copilot-attendant/config.yaml` (override with `--config` or
`$GH_COPILOT_ATTENDANT_CONFIG`). Command rules use exact words or a trailing
`:*` prefix; unscoped tool rules are globs on `toolName`. Deny wins. A bash
command line is allowed only when every simple command matches. Set
`allow.ghRead: true` to opt in to the built-in `gh` read preset (default false);
it checks supported operations, flags, and explicit hosts even without leading
assignments. Explicit command rules remain independent and can allow broader
forms without assignments, such as `gh pr view --web` via `gh pr view:*`.
Set `allow.gitRead: true` to opt in to selected direct Git read forms. Unknown
options and mutating branch/tag forms fall through. Git config, helpers, hooks,
inherited environment, and incidental metadata writes are not constrained.
`git -C` can select other repositories. Existing explicit command rules remain
independent and can be broader.
Set `allow.shellDisplay: true` to opt in to selected `basename`, `cat`, `cut`,
`dirname`, `echo`, `find`, `head`, `jq`, `ls`, `nl`, `printf`, `pwd`, `sed`,
`sort`, `stat`, `tail`, `tr`, `uniq`, and `wc` forms. Existing file operands
resolve within the hook cwd or any `allow.scopedTools.paths` root, including
symlink resolution; `find`, `ls`, and `stat` also accept directories. Options
precede file operands; use `--` before `sort`, `tail`, or `uniq` filenames
beginning with `+`. `uniq` permits at most one input; `stat` excludes ambiguous
`-f` and `-t`; `find` excludes link-following, execution, deletion, file-output
and reference-file predicates. `sed` accepts only numeric or `$` addressed `p`
scripts, and `jq` accepts static selectors such as `.items[] | .name`.
`basename`, `dirname`, `echo`, and `printf` process text.
`sort` excludes explicit output files, temporary directories and external
programs, but can create its own temporary files outside permitted roots.
Unsupported forms, unquoted tilde expansion, redirections, unknown shell tool
arguments, unpiped stdin (except `jq -n`), and unsafe command mixtures fall
through. The live CLI additional-directory permissions are unavailable to the
hook and fall through to normal CLI permissions. Existing explicit command
rules remain independent; path checks are not a sandbox and do not control
filesystem races, inherited environment, shell functions, or executable lookup.
Leading environment assignments can be ignored for configured allowed commands
and the preset, subject to the environment assignment policy. When any segment
has assignments, direct `gh` commands remain limited to the built-in read-only
set even when matched by an explicit rule. The default is an
allowlist; optional denylist mode is broader, excludes common Go execution
controls, and always excludes `PATH`. Only fixed values and whole
`$NAME`/`${NAME}` references are accepted. The preset and assignment-bearing
requests check explicit `gh` hosts against the default `github.com` trust and
configured `trustedHosts`;
assignment values are redacted from hook logs. Denylists do not detect every
execution-control variable, executable value, inherited setting, or subprocess.
`go build:*` allows arbitrary flags, including `-toolexec`. Other expansions,
subshells, and file redirections are not decided. Unverified `gh` commands or
flags do not match the preset or assignment-bearing requests; explicit command
rules can still permit them without assignments. Opaque tool arguments are not
automatically allowed, but matching explicit tool deny rules still deny them.
PowerShell is never allowed, and tool rules never allow shell tools.
`allow.scopedTools` uses exact
tool names and supports
`view`, `rg`, `grep`, and `glob` with literal absolute path roots, not glob or
regular-expression paths, or `web_fetch` with exact HTTP/HTTPS URLs.
Alternatively, set `currentRepository: true` on a `web_fetch` scoped rule
(default false; mutually exclusive with `paths` and `urls`) to approve HTTPS
Web, repository API, and raw file URLs for the hook cwd's Git `origin` fetch
remote. It also requires `allowDespiteNativeDeny: true`. The first fetch URL,
including Git `insteadOf` rewriting, determines the repository; push URLs,
upstream, `GH_REPO`, and inherited `GIT_*` overrides do not. Resolution works
from subdirectories and worktrees, with a two-second timeout. Missing or
unresolvable origins produce a sanitized progress warning unless another rule
matches independently. GitHub.com API/raw hosts and Enterprise `/api/v3/repos`
and `raw.HOST` URLs are supported, limited to that repository's path boundary.
Only HTTPS requests with no port or port 443 match; HTTP(S) remotes with
non-default ports are unsupported. Credentials, traversal, encoded separators,
and nested escapes in request paths are rejected. Queries and fragments are
unrestricted, and redirects are not checked. Git remote configuration is
trusted and can change the approved repository.
Each URL rule requires `allowDespiteNativeDeny: true`: hook approvals can bypass
native denials such as `--deny-url`, without changing the native setting. Do not
assume native deny rules take precedence for other tools.
Unknown arguments and unresolved or out-of-scope paths fall through. Do not
combine an unscoped allow pattern with a scoped rule for the same tool.
Strict scoped mode rejects read presets, command rules, unscoped allows
other than `list_repositories`, and deny rules other than exact supported tool
names. Scoped rules are not a sandbox: recursive tools rely on not following
nested symlinks, other hooks or filesystem changes can affect execution, and URL
redirects are not restricted. Do not install the hook or add allow rules unless
the user asks; a `:*` rule authorizes every remaining argument. Test a rule with:

```sh
echo '{"toolName":"bash","toolInput":{"command":"git status"}}' |
  gh copilot-attendant hook permission-request
```

`hook status` shows whether the hook file exists and was generated by
`hook install`, its mode, and the config it reads (enabled, disabled, missing,
or invalid) with rule counts and the gh read preset state; in preToolUse mode
it warns about other `permissionRequest` hook files in the same directory.
`hook disable` sets `hooks.disabled: true` so the hook makes no decisions
without uninstalling it; `hook enable` removes the flag and fails if the config
would be invalid. Both keep other rules and comments and use the config pinned
by the installed hook unless `--config` is given; changes apply to the next hook
call.
On Linux and on macOS builds with cgo ACL support, calculated allow and deny
hook evaluations are recorded by default in
`$COPILOT_HOME/gh-copilot-attendant/permission-hook/events.jsonl` (default
`~/.copilot/gh-copilot-attendant/permission-hook/events.jsonl`).
Set `hooks.logging.disabled: true` to disable logging. Successfully evaluated
no-decision calls record timestamp, event, safe tool name, decision/output
state, and a fixed reason category; they do not record session IDs, request
arguments, paths, or URLs. Missing or disabled configs and errors before
evaluation are not logged.
Configuration or input errors emit a sanitized progress warning and return no
decision. A supporting Copilot CLI displays the warning. Normal permission
handling may allow the call, and hook deny rules are not applied when evaluation
fails. A failure to start, crash, or output-write failure can still cause
`preToolUse` to fail closed; hook timeouts fall through. Allow and deny records
include the command line, path(s), or URL, truncated to fit 1,024-byte records;
other arguments and raw errors are excluded. Commands can contain secrets, and
tool names and session IDs may be sensitive; the log grows until manually
managed. `hook status` shows the logging setting and path, not successful writes.
Use `hook status --recent 7d` to summarize evaluations from the current Copilot
profile. The summary scans at most the latest 64 MiB, groups results by event,
tool, decision, reason, and output status, and never prints recorded targets.
Older hook versions did not log no-decision calls; missing, disabled, or
unlogged hooks are not visible. A no-decision evaluation means normal permission
handling continued, not that the CLI necessarily showed a human prompt. A record
does not prove that the CLI accepted a decision. An installed hook's pinned
executable must be updated separately from a dashboard source runner.
`hook uninstall` removes only a hook file generated by `hook install` (use
`--force` otherwise) and keeps the rules config; running sessions keep the
hook until restarted. Do not disable, enable, or uninstall unless the user asks.

See the [usage guide](../../docs/usage.md#hook).

### metrics report

Reads the Copilot usage metrics API of an organization (`--org`) or enterprise
(`--enterprise`) and renders a shareable summary for people who cannot view the
usage metrics dashboard. Requires usage metrics API access (e.g. an org owner)
and the "Copilot usage metrics" policy. Uses the latest 28-day report by
default, or 1-day reports with `--day` or `--since`/`--until`. `--section`
selects kpi, trend, feature, language, model, ide, repository, team, and user
(user is opt-in). Active-user metrics are never summed across days; missing
values are `n/a`, and missing days are reported as partial data (`--strict`
fails instead). `--format md` (alias `markdown`) or `--format html` renders
Markdown with mermaid charts or
self-contained HTML with collapsible sections and tables. JavaScript enables
table sorting and numeric heat colors. Sections are expanded by default; tables
are expanded in normal HTML and collapsed with `--rich`. In either HTML mode,
hovering or focusing a day in a time-series chart reveals its available points
and tooltip; missing days remain empty. Stacked-area points mark cumulative
boundaries, while tooltips show each series' share. Without JavaScript, browsers
supporting CSS `:has()` show a simplified tooltip on hover or focus, placed
next to the target where CSS anchor positioning is supported; it can be scrolled
with the pointer. Each chart's **Chart values** disclosure lists the full
values. With
JavaScript enabled, printing temporarily expands all sections and tables, then
restores their screen state. `--rich` adds KPI cards and breakdown charts to
HTML and requires `--format html`.
The per-user section, including login names, is included only with
`--section user` or `--section all`, in either mode. The per-user tables and
charts omit accounts GitHub confirms are organizations by ID, including in
billing. Unverified accounts are kept; other sections are not filtered.
`--include-user-billing` adds gross (before discounts) and net (after discounts)
AI credit amounts in USD for the calendar month of the first report day, plus
current per-user budgets in USD. When the last report day is in a different
month, both amounts are shown for that month too; an asterisk marks a
month-to-date column. For Enterprise billing,
users without a visible individual AI credit budget get an effective budget
lookup, which can return an inherited limit. Numbered notes below billing
tables explain partial data, effective budgets with an unknown SKU, and
estimated percentages. For each displayed month,
budget usage compares gross USD with the current budget, not the Web usage
meter. Percentages with an unknown budget SKU are estimates. Missing
gross amounts and missing or nonpositive budgets yield `n/a`.
A reported zero is `$0.00`; empty usage is `no_usage`. Billing API failures
warn on stderr without discarding data from the other billing endpoint.
For an enterprise-owned organization, add `--billing-enterprise <slug>` to
`--org` and `--include-user-billing` with `--section user` or `--section all`.
It uses the same host and keeps the metrics and user list organization-scoped.
Charges and budgets are from the enterprise, and charges can include usage
from other organizations. Use the slug, not a URL or ID. Enterprise billing
access is required.
`--include-team-billing` optionally adds a separate By team (billing) table
with organization metrics and `--section team` or `--section all`; it is not
supported with `--enterprise` metrics. User billing display remains independently
optional. The enterprise billing override also works with team billing.
It fetches current visible organization teams and members, including inherited
memberships returned by GitHub, not historical memberships. Confirmed
organization accounts are excluded from billing. Each report user's full
monthly gross/net and current personal budget count in every team they belong
to; totals and member counts overlap. Members counts report users, not the
whole roster. Budgets sum personal budgets, not team budgets. Percentages
compare summed gross with summed personal budgets and require complete
coverage and a positive budget sum; unknown SKUs produce estimates. Partial
values show known subtotals, all missing values are `n/a`, and empty usage is
missing rather than zero. No visible team does not prove no membership in
inaccessible teams. Team/member API errors abort the report. Both billing
tables share per-user/month collection; `--top` applies after team aggregation
by first-month net subtotal. Without the flag, no current membership requests
are made, and the existing daily By team usage section is unchanged.
Rich HTML adds monthly horizontal Gross and Net charts to By team (billing).
They use a shared USD scale and the same teams and order as the table after
`--top`. Missing values remain `n/a`; partial subtotals and month-to-date
periods are marked separately. Markdown and non-rich HTML omit the charts.
With both billing flags and the team and user sections, HTML offers a
single-team filter on By user (billing), including All teams and No visible
team. It uses current visible memberships; multi-team users match each team.
The filter selects users before the first-month Net `--top`, then column
sorting reorders that selection. Teams are not limited by the team table's
`--top`. Visible ranks, match counts, and heatmaps update. JavaScript is
required; without it the selector is hidden and the initial all-teams top
remains. Markdown is unchanged. HTML embeds all billing rows for filtering,
so `--top` is not a privacy boundary.
Model usage per chat
mode and Model usage per language detail tables are present in Markdown and
HTML without requiring `--rich`. They list every reported model/chat-mode or
language/model pair regardless of `--top`; counts sum available values, and
shares use valid nonnegative counts in the corresponding detail breakdown.
Missing counts and zero-denominator shares are `n/a`. Empty names appear as
`(not reported)`; Other and Unknown names remain separate in the tables.

Requests per chat mode appears below Average chat
requests per active user as a daily stacked bar chart using
`user_initiated_interaction_count` for `chat_panel_*_mode` entries in each
day's `totals_by_feature`, including Plan. Missing counts remain `n/a`;
incomplete days are marked with `*` and show a subtotal of known counts (or
`n/a` if none), without total shares. When no chat-mode feature is reported, the
chart is omitted. Chart areas, points, and bars show labels and values in
tooltips on hover or keyboard focus. Daily chart tooltips show all series for
that day, with missing values shown as `n/a`. Stacked-bar tooltips list every
displayed series and, when complete, the
bar total with counts and shares; missing values are `n/a`. Tooltips omit chart
titles. With JavaScript, they align numeric columns, and long tooltips can be
scrolled over the chart or with arrow keys while focused. Model usage per day
and Language usage per day are 100% stacked area charts, using each day's
reported model interaction or language activity total as 100%. Zero-total days
have no area. Boundaries are smoothly interpolated between days with data;
missing series taper to no area at their day, but remain `n/a` in tooltips. These
area charts do not use the section theme; named series are colored by a hue
gradient from blue toward red and purple, ordered by total over the report
period, with gray for Other.
Language usage uses a percentage pie
chart, grouping languages below 1%
into Other; exactly 1%
stays separate, and tooltips retain counts. Model usage per language uses a
vertical stacked bar chart titled "Model usage per language (code-generation
activities)"
(horizontal axis: languages; stacks: models; vertical axis: percentage of
code-generation activities across all languages). Its axis maximum follows the
largest language total percentage, rounded up to a whole percentage point
(minimum 1%). Other, Others, and Unknown (including Unkown) are combined as
Other in these charts; the Other language bar is placed rightmost. Chat model
usage (interactions) is a percentage pie chart based on model interactions;
shares below 1% and unknown models are grouped into Other, with counts in
tooltips. Additive activity charts are capped at seven categories (the palette
size), including Other; retain the largest totals and combine the rest. Stacked
charts cap their breakdown segments separately. IDE user series remain separate
because users can overlap.

Model usage per language keeps the top five languages by activity total plus
Other, and appears beside the language usage pie chart (vertically on narrow
screens). By team includes paired
Team usage pie charts for user-initiated interactions and code-generation
activities, stacking vertically on narrow screens. Each independently uses all
reported teams regardless of `--top`, groups shares below 1% and excess
categories into Other, and shows at most seven categories including Other.
Tooltips show reported counts and shares of activity attributed using same-day
team membership. Multi-team users count in each team, so shares are not an
organization-wide breakdown. Ambiguous team labels include team IDs. Missing
and zero counts have no slices; charts without positive counts are omitted,
and a single available chart uses the full width. By user includes rose-themed
paired charts using all reported users regardless of `--top`: Interaction per
active days (top seven, reported interactions divided by days with a user
record, including zero-interaction days) beside users by
surface (vertical bars; users may count in several), then reported days
distribution (`1`, `2–3`, `4–7`, `8–14`, `15+` days) beside acceptance rate
distribution (`<20%` to `≥80%`, including rates above 100%). Missing
interaction values are excluded from totals; users without reported interactions
are omitted. By repository includes horizontal stacked bars for reviewed,
created, and merged pull requests. The
reviewed chart compares PRs reviewed with Copilot to those without a Copilot
review; created and merged charts compare Copilot-created PRs with
other-created PRs. Their tooltips show counts and shares. Copilot review
suggestions by repository compares generated and applied counts in separate
bars, not as an acceptance rate; the events may concern different suggestions.
Partial period totals are marked
and show only known counts. Copilot reviews
per day by repository stacks daily counts by repository. Available days with
no repository activity count as zero; missing reports or values remain `n/a`.
Incomplete days are marked, and their tooltips show a displayed subtotal
without shares. Each chart independently shows the top seven repositories plus
Other, using all reported repositories regardless of `--top`. Review counts
sum daily reports, so a PR reviewed on multiple days can be counted more than
once. Model usage per chat mode is a vertical stacked percentage chart using
only `chat_panel_*_mode`
entries in the model/feature breakdown (Agent, Ask, Edit, Plan, Custom, and
unknown as Other). The horizontal axis is model; percentages use the total
interactions across all chat modes. Inline chat and other non-mode features are
excluded. The chart retains the top five models by chat-mode interaction total
plus Other, beside the Chat model usage (interactions) pie chart (vertically on
narrow screens).

Blue numeric table backgrounds encode relative values within each
column. Bars are not normalized separately per language. Pie slices and legend
entries also support tooltips. User-level reports are also fetched when
selected team data or aggregate IDE active-user counts require them. The IDE
active users card estimates distinct users with a reported IDE from the first
day of the calendar month through the report end day, deduplicating across
days and IDEs. It can differ from GitHub's dashboard when IDE details are
unavailable. Daily user reports outside the selected period are fetched when
needed for this card only and do not change the user or team tables. Missing
days make the estimate partial, or `n/a` when no day is available; `--strict`
fails if these reports are missing. Inline completion charts use only the
`code_completion` feature: suggested and
accepted counts, plus accepted / suggested as a percentage. The charts appear
side by side (vertically on narrow screens) and exclude chat and agent
activity. Use `--output-dir` for multiple formats.
`--create-issue` or `--issue` attaches the reports as issue artifacts in
`--repo` (public repositories need `--allow-public`); artifacts with the same
name are updated. Artifact names replace unsupported characters with spaces
to meet GitHub's naming restrictions; issue titles are unchanged.

`--pages --format html` publishes HTML and a history index to an existing
Organization-owned private/internal project repository on GitHub Enterprise
Cloud. `--repo` is optional and defaults to the current repository; the
destination must have an initial commit and cannot be an Organization site
(`<org>.github.io`). Pages publication cannot be combined with `--create-issue`,
`--issue`, or `--allow-public`. It does not create the repository.

If the destination has no Pages site, `--pages` initializes it: the CLI creates
an isolated `copilot-metrics-pages` branch with no inherited files, or reuses
it only when it already holds a valid managed history (so re-running resumes an
interrupted setup). It verifies private visibility before enabling the branch
source and checks the managed site before fetching metrics; an empty or
placeholder site may briefly be public during setup. Unrelated existing sites
and unmanaged branches are rejected, not overwritten. Failed initialization may
leave resources to inspect before retrying.
Initialization needs repository administration access and Pages write
permission; publication needs Contents write and Pages read permission.
Organization policies, SSO authorization, and branch rules still apply.

Only repository readers can view the private site; internal repositories can
have a wider Enterprise audience. Reports may include repository and team names
by default and login names with the user section. Keep visibility and publishing
settings restricted: pre-commit checks cannot prevent later administrator
changes. History keeps one entry per source host, Organization/Enterprise, and
date range; reruns update that entry without a tool-imposed history limit.
Previous contents remain in Git history, and GitHub's limits still apply.
Pages with multiple formats requires `--output-dir` to retain Markdown locally.
Success reports the source URL/branch/commit, not verified deployment; check
Pages separately. A workflow's `GITHUB_TOKEN` does not trigger branch-based
Pages builds.

```sh
gh copilot-attendant metrics report --org example-org --format html --rich \
  --pages --repo example-org/private-reports
```

Per-user data may be sensitive, so confirm before requesting
`--section user`, `--section all`, or publishing. See the
[usage guide](../../docs/usage.md#metrics-report) for the full flag reference.

### session stats

Reports tool, path, and URL permission statistics, plus per-session usage
totals (premium requests, AIU, token counts) from local GitHub Copilot CLI
session history. Usage is broken down by working directory and model, including
unfinished sessions. Request usage records and cumulative checkpoints/shutdown
snapshots are combined without double counting. Model request counts are
separate from permission requests. The model breakdown uses request records or
`modelMetrics` and appears as `MODEL_USAGE` / `ByModelUsage`.
`--include-daily-usage` (default false) exports `DailyUsage` version 1 in JSON:
local-date totals and untruncated model rows, with incomplete breakdowns and
untimed sessions. It follows usage scope, time bounds, and Agent mode selection;
other permission filters and `--top` do not apply. Snapshot deltas may include
earlier usage and are attributed to their recorded dates. Session counts can
overlap across models and days.
`HOOK_ACTIVITY` / `HOOK_TOOL` / `HOOK_TARGET` and JSON `HookActivity` version 1
separately count recorded allow and deny hook decisions, output states, and
processing outcomes. They exclude no-decision records, which can be summarized
separately with `hook status --recent`; neither view proves CLI acceptance or
represents all permission requests.
Scope and record-time bounds apply; permission filters do not, and `--top`
limits tool and target rows. `ByDecisionTool` groups tools for allow and deny
independently, with a separate Top limit for each; totals are not truncated.
`HOOK_TARGET` (`ByTarget`)
groups allow/deny invocations by decision, tool, and recorded target. Missing,
unmatched, ambiguous,
unscopable, and unavailable attribution counts cover the whole time window.
Unscoped totals already include them; scoped totals exclude them. Attribution
uses readable metadata; duplicate IDs are not guessed. Malformed and
unsupported records are file-wide coverage gaps.
Log states distinguish available, missing, unreadable, unsupported, and partial;
missing or incomplete data does not prove hooks did not run.
`AGENT_MODE` / `ByAgentMode` groups permission requests and their approval,
location-approval, denial, and unresolved outcomes by the `agentMode`
snapshot at permission evaluation. First-seen request identities count
once. Missing, null, empty, or malformed modes are `unknown`; future
nonempty mode names remain distinct. Do not infer modes from session
changes, defaults, models, or main/subagent roles, or attribute usage or
duration to them. All scope, request-start time, and permission filters
apply; later completions still resolve selected requests. `--top` limits
rows sorted by request total, then mode name, without truncating overall
request totals. Unlogged requests cannot be reconstructed.
Use repeatable `--agent-mode <mode>` to match recorded modes exactly and
case-sensitively; `unknown` includes missing or invalid modes. Multiple
values are alternatives, combined with the other permission filters. The
mode filter also limits usage totals and the CWD, model, and agent usage
breakdowns to sessions with a matching in-window permission request; all usage
of those sessions is counted because usage records have no mode.
`PERMISSION_MODE` / `ByPermissionMode` groups the same request outcomes by the
`permissionMode` snapshot at evaluation start, separately from Agent mode.
Missing, null, empty, or malformed values are `unknown`; future nonempty
values remain distinct. Do not infer this mode from defaults or assessments.
Repeatable `--permission-mode <mode>` matches exactly, including case and
whitespace. To select human decisions while Assisted Permissions was enabled:

```sh
gh copilot-attendant session stats --period 7d \
  --permission-mode assisted --decision-source human_response
```

Human decisions include denials; add `--result approved --kind shell` for
approved shell requests. Results match exactly, so approved variants such as
`approved-for-location` require separate `--result` values. Command breakdowns
count identifiers once per request, not full command lines or execution history.
An `assisted` snapshot does not prove that a safety review ran.
Use repeatable `--result <value>` to match exact recorded permission results,
including specific denied variants. Use repeatable
`--command-access <read-only|read-write>` to select requests containing
commands with those attributes; a mixed request can match both. This command
attribute filter is distinct from `--operation`, which classifies each whole
request. These filters affect permission statistics, not usage.
Use repeatable `--sandbox <applied|not-applied|unknown>` to select requests by
the `sandboxApplied` outcome recorded for their tool execution. `SANDBOX` /
`SANDBOX_TOOL` (`Sandbox` in JSON) count completed shell executions and other
completed tools with a usable outcome (`unknown` for shell executions with no
recorded outcome; opt-out requests are counted in `OptOutRequested`), and
`SANDBOX_REQUEST` (`BySandbox`) groups permission requests. Unfinished calls are
excluded. Execution statistics follow session scope, completion-time bounds, and
`--sandbox` only.
`UsageAgentModes` lists the modes applied to usage. Other permission filters
do not affect usage, and no permission filter affects Fusion or user-question
statistics.
`AGENT_USAGE` / `ByRoleUsage` separates main, subagent, and unknown usage from
request metadata; do not infer roles from model names. Checkpoint-only usage may
have no model, request, or token breakdown. `UsageIncompleteSessions` flags
incomplete breakdowns, whose request/token counts are recorded subtotals.
`UsageRequests` is the API request total. Usage time bounds select recorded
updates; cumulative snapshots are
differenced against earlier recorded totals and may include usage before the
selected period. Role usage is never truncated by `--top`.
JSON `SessionActivity` version 1 counts distinct sessions with timestamped
events per CLI-host-local date/hour, not continuous activity or idle time.
Repeated local clock hours are combined. Scope and inclusive-since /
exclusive-until bounds apply. Agent mode alone selects permission requests by
request time. Sandbox selects completed executions in its states by completion
time; unfinished calls are excluded and missing outcomes are `unknown`. With
both filters, the execution must link to a request in a selected Agent mode;
the request can be outside the time window. `AgentModes` and `SandboxStates`
record the applied selections. Other permission filters and `--top` do not apply.
Coverage identifies partial, outside, and nonexistent local hours. Untimed
and malformed events are counted across scoped logs and cannot be placed in a
time window. The scan time is not an implicit upper bound; future timestamps
can extend the display range.
`FUSION` / `Fusion` counts recorded resolved turns by pattern and usage records
by pattern, phase, role, and usage model. A phase count requires both a Fusion
ID and phase ID; unidentified records and incomplete AIU coverage are shown
separately. AIU is a recorded subtotal, not inferred from checkpoints or planned
phases. A turn or phase can appear in multiple rows. Directory/session scope
applies, and time bounds select each Fusion event independently; events without
timestamps are excluded when a time bound is set. Permission filters do not
apply. `--top` limits Fusion breakdowns, not totals. Older or
incomplete logs cannot establish non-use of Fusion. Active sessions may change
while scanning, so shared and Fusion totals are not an atomic snapshot.
JSON `Fusion.Usage` version 1 contains independently aggregated totals and
model, workspace, and request-role groups for explicitly tagged usage records.
Each metric reports observed, complete, and excluded record counts; missing
values are not zero. Premium requests use multipliers for user or unspecified
initiators, following the shared collector; other initiators are excluded.
See the
[usage guide](../../docs/usage.md#session-stats) for the full flag reference.

### vscode stats

Reports tool usage, LLM token/usage, turn, and subagent statistics from VS Code
GitHub Copilot Chat debug logs for the Local harness, including recursively
referenced subagent logs counted once each. Child activity contributes to the
parent workspace without increasing parent session counts. Internal
title-generation child logs and unreferenced files are excluded.
Time bounds apply to individual events, even when the child invocation is older.
`--agent` scopes models, AIU, tokens, tools, turns, and workspace totals to matching
subagents' own logs. Main-agent and differently named descendant usage is excluded;
multiple patterns include any matching name. Without `--agent`, all parent and
referenced child activity is included. Tool and model filters apply
independently within that scope.
Missing child logs produce warnings without dropping recorded matching invocations.
`--include-log-stats` (optional, default false; incompatible with `--agent`) exports
versioned, untruncated normalized per-log metrics and parent/invocation
identities in JSON. No raw events or conversation content are exported.
`SANDBOX` / `SANDBOX_TOOL` (`Sandbox` in JSON) count terminal tool calls by the
`isSandboxWrapped` value recorded in chat session logs (`applied`,
`not-applied`, or `unknown`). Repeatable `--sandbox` restricts only these
statistics; `--tool`, `--model`, and `--agent` do not apply, and `--top` limits
only per-tool rows.
See the [usage guide](../../docs/usage.md#vscode-stats)
for the full flag reference.

VS Code Copilot harness (Agent Host) sessions recorded locally under
`~/.copilot/session-state` use CLI-format logs and are included in `session stats`,
not `vscode stats`. The source depends on the harness, not the VS Code version.

## Dashboard canvas

The dashboard defaults Top to 20; Reset and an empty Top field also use 20.
Previously saved Top values are preserved.

The normal CLI and VS Code Usage panels include line charts of daily AIU, input-plus-output
tokens, API requests, and sessions with usage. Total and model lines share a
scale with a vertical axis of rounded ticks and have distinct colors; the total
is dashed. Point values are shown on hover and focus rather than above points.
Select a model to
highlight it, or open Values by date for all values. Dates use the collector
host's local time; chart labels show month and day, while hover and focus
descriptions and Values by date retain the year. Only dates with recorded
usage appear, equally spaced; lines join consecutive displayed dates, not
necessarily consecutive calendar days, and unavailable values break the line.
VS Code counts distinct parent chats with matching model requests;
CLI counts sessions with recorded usage updates. Model session counts overlap.
Incomplete metrics are marked and uncertain zeroes show `n/a`. CLI snapshot
deltas may include earlier usage. The graph follows the current scope and time
filters and is not truncated by Top. CLI Agent mode selects sessions over the
whole window, while VS Code Agent filters project cached log details. Fusion-only
does not show the graph. Older collectors show an unavailable message instead
of fabricated values.

In the GitHub Copilot app, the `copilot-attendant-dashboard` canvas (provided by
`.github/extensions/attendant-dashboard` in this repository) visualizes the same
`session stats` and `vscode stats` results. See its
[README](../../.github/extensions/attendant-dashboard/README.md) for open inputs
and actions.

On macOS, the `source` runner searches standard Homebrew and Go installation
directories after the inherited `PATH`.

Period offers This month and Last month using the browser's local calendar
boundaries. This month runs from month start to now; Last month ends exclusively
at this month's start. Apply saves concrete Since/Until timestamps, not a rolling
calendar preset. Editing either bound clears the calendar selection; choosing a
rolling period clears both bounds, while None preserves them.

The VS Code tab always displays a harness warning, even while loading or without
data. It reads Copilot Chat debug logs from the Local harness. Locally recorded
VS Code Copilot harness (Agent Host) sessions are included in the Copilot CLI tab.
The tab depends on the harness, not the VS Code version.

Click a VS Code Subagents entry to scope all usage to that subagent's own logs,
excluding the main agent and differently named descendants. Remove the Agent
filter chip to return to the unfiltered agent scope; other filters remain in
effect. VS Code Agent and Top changes project the cached dataset locally without
invoking gh. Initial loading, explicit Refresh, and scope/time/session/tool/model
changes fetch new log details. Parent chats and shared logs are deduplicated
before Top is applied. `get_data`, `get_summary`, and Ask agent all use the same
filtered projection. The displayed command is an equivalent CLI command;
`fetchCommand` in summaries is the actual data fetch. Use `refresh` with
`force: false` and a query patch to change Agent filters without fetching; the
action's default `force: true` deliberately refreshes the dataset.

On the Copilot CLI tab, enable **Fusion usage only** or set query
`fusionOnly: true` to include only usage records explicitly tagged as Fusion,
not entire sessions. The view and agent-facing data exclude permissions, user
questions, resolution events, planned phases, and checkpoint-only usage.
Permission filters are retained but inactive until the switch is off; the
switch does not affect VS Code. Unknown model/workspace values stay unknown.
Role groups use request provenance, not Fusion phase roles; missing agent
provenance remains unknown. Coverage distinguishes
missing from recorded zero, and usage records are not necessarily distinct API
calls. Per-session, per-record, and per-1M-token costs require complete inputs.
Model and workspace share bars compare recorded AIU subtotals for listed groups;
missing AIU is excluded, so incomplete coverage can affect proportions.
The cards and Models, Workspaces, and Agent usage tables follow the normal
view's order and notation where comparable, but usage records are not API
requests. Both views show cache read, cache write, and uncached input totals.
AIU and AIU unit costs always show two decimal places (for example `1.00`) in
both CLI and VS Code views; positive values below 0.01 display as `<0.01`.
Daily usage axis ticks stay compact.
Counts retain source-specific semantics. Fusion model and workspace token bars
require complete prompt, cache read, cache write, uncached input, and output
totals, with prompt equal to the sum of its components. Cache hit requires
complete prompt and cache-read totals
and a valid nonzero denominator; otherwise it is unavailable.
Token counts use the normal view's compact notation. Hover over a token total
for its exact recorded count and coverage. Partial token, AIU, and API-time
subtotals are formatted without overstating their `≥` values.
Top independently limits rows, not totals. Models use the normal view's unit
selector and cost comparison bars, with per-session, per-usage-record (default),
or per-1M-token costs. Click a heading to sort; Top selects models by recorded
AIU before local sorting. Model unit and sort preferences persist separately
from the normal view. Workspaces also use the per-session, per-usage-record, or
per-1M-token unit selector and comparison bars, with separate unit and sort
preferences from Models and the normal view. Sorting applies to workspace
groups selected by Top.
Matching cached data is
projected immediately; scope/time/session/Top changes or Refresh fetch again.
`get_data`, `get_summary`, and Ask agent share the projection; the permission
suggestion preset is unavailable. The displayed command fetches unfiltered
stats, so it is not equivalent to the local Fusion filter. Unsupported CLI
builds fail explicitly; update the CLI or use the `source` runner.

In the normal view, both tabs have a Models table comparing AIU per session,
per API request (default), or per 1M tokens. Session units use each model's
recorded `Sessions` count, never the overall session count. Missing counts or
zero denominators show a dash;
missing counts also display an explanation. Current VS Code statistics do not
report model session counts.
The normal CLI view has a Session activity heatmap with 30-day navigation and
horizontal scrolling at the bottom of the dashboard. Its heading toggles the
panel, which starts expanded and stays expanded or collapsed across dashboard
updates. Each cell counts distinct sessions with an event in the host-local
hour, not active time. Agent mode alone counts matching `permission.requested`
events by request time. Sandbox counts matching completed executions by
completion time; with both filters, the execution must link to a request with
a selected Agent mode. `*`, `–`, and `×` identify partial, outside, and
nonexistent hours. Footer totals add the
daily counts for each hour on the displayed page, so a session can count on
multiple days. Averages include zeros and partial hours once per covered day;
outside and nonexistent hours are excluded. A summary asterisk means it includes
partial hours. Footer cell colors use the heatmap scale relative to the largest
value in each summary row. Untimed/malformed coverage gaps are shown separately.
`get_data` exposes the aggregate; `get_summary` and Ask agent cap their list at
ten recent recorded dates and report omissions. Older CLI results require an
updated CLI or the `source` runner. Fusion-only and VS Code exclude this panel.
Usage panels in both views follow the same order when data is available: model
AIU share, Models table, workspace AIU share, then the Workspaces table.
In the normal CLI view, User questions precedes Agent usage and the Copilot
Fusion panel; Fusion-only excludes user questions and permissions.
Panels are grouped into collapsible categories whose headings toggle them:
Usage, Permissions, and Session activity in the normal CLI view; Fusion usage
in the Fusion-only view; and Usage and Tools on the VS Code tab. The
Permissions category holds the Summary panel (permission cards, legend, and
response wait), Agent modes, Permission modes, Results, Decision
sources, Read-only vs read-write, Sandbox (requests), Tool kinds, Commands,
Paths, URLs, and Working directories.
Hook activity, placed directly above Session activity, shows the versioned
hook aggregate separately from permission requests. Its allow and deny graphs
show each tool's share of recorded decisions of that type, including an Other
row for decisions omitted by Top. Tool and target detail tables start collapsed
and retain their state across updates and view changes. `get_data`, `get_summary`,
and Ask agent preserve counts and coverage; summaries cap each tool and target
list at ten and report unlisted decision counts. An older CLI without tool
breakdowns requires an update or the `source` runner. Fusion-only and VS Code
views exclude the panel.
Each panel, including Models, Workspaces, and Copilot Fusion, also collapses
independently. Categories and panels start expanded, except Daily usage, which
starts collapsed; all keep their state across
dashboard updates and view changes. CLI and VS Code panels keep separate
states; matching CLI panels share state with the Fusion-only view. A panel's
Clear button remains available when collapsed and does not toggle the panel.
Option-clicking any category or panel heading expands all included disclosures
when any are collapsed, or collapses all when they are already expanded. The
Usage and Permissions categories are excluded; their inner panels are still
included.
The normal CLI permission view shows Agent modes and their request outcomes.
It shares `ByAgentMode` with `get_data`, `get_summary`, and Ask agent.
Click a mode to add an exact permission filter; Clear removes only the mode
filter. Other permission filters and Top apply. Usage is limited to sessions
with a matching request; Fusion and user-question statistics are unaffected.
Older attendant builds without `ByAgentMode` omit the panel. Older CLI logs
without modes contribute to `unknown`. If the selected attendant CLI does not
support `--agent-mode`, update it or choose an up-to-date source runner.
Reload the dashboard extension if an older running provider does not support
the filter. Fusion-only excludes Agent modes with the other permission
statistics and retains the selection for the normal view.
Click Results and Read-only/read-write rows to filter by exact result or
matching command access; a mixed request can match both command-access values.
The Permission modes panel shows request outcomes by recorded permission mode.
Select `assisted` and `human_response` in Decision sources to filter human
decisions while Assisted Permissions was enabled; optionally select `approved`
in Results and `shell` in Tool kinds. Clear removes only the permission-mode
filter. This filter does not affect usage, session activity, Fusion, sandbox
execution, or user-question statistics. `get_data`, `get_summary`, and Ask
agent share the breakdown. Older CLI results omit the panel; unsupported
`--permission-mode` requires an updated CLI or the `source` runner.
Sandbox panels (Copilot CLI and VS Code tabs) show sandbox outcomes; click a
state to add a `sandbox` filter. Older attendant builds without `--sandbox`
report an error; update the CLI or choose the `source` runner.
The CLI tab also shows Agent usage (main / subagent / unknown) and incomplete-usage
notices. Normal-view agent unit costs require available row inputs and no
reported incomplete session breakdowns; this is not per-record coverage.
Fusion-only costs require complete record coverage. Fusion-only model and agent
tables include recorded API time; the normal model and agent tables omit it
because comparable per-record time coverage is unavailable. The normal
collector does not expose Fusion's per-metric record coverage. Click any Agent
usage heading to sort and click again to reverse. The
normal view defaults to role ascending and ignores Top. The Fusion-only view
defaults to recorded AIU descending; Top selects role groups by recorded AIU
before sorting, so set Top to 0 for all groups. Unavailable values sort last
and partial values use their recorded subtotal. Sort preferences persist across
reloads independently for the normal and Fusion-only views. Refresh reads the
latest recorded totals; it does not continuously poll logs.
Click any column heading to sort the listed models, and click again to reverse
the order. Set Top to 0 to include all models in the comparison.

In the normal view, both Workspaces tables compare AIU per session, per API
request, or per 1M tokens (default: session), with comparison bars and clickable
metric headings. The default sort is AIU descending; missing metrics and zero
denominators show a dash and sort last. Set Top to 0 to include all workspaces.
Preferences are independent per tab and per table.
Filterable panels have a Clear button that clears only their corresponding filter
group. Workspaces, workspace shares, and Working directories clear scope to all
workspaces. Other filter groups, period/time bounds, session, and Top are preserved.
Buttons are disabled when no matching condition is active. CLI model, role
usage, and Fusion panels have no Clear button because those axes do not support
filtering.

CLI workspace request counts use `ByCWDUsage.Requests`, never permission or premium
requests. VS Code workspace sessions use `ByWorkspace.Sessions`, and API request
counts use `ByWorkspace.LLMRequests`. Older builds may lack these fields; do not
infer them from tool calls or turns. Workspace token accounting matches Models.

CLI models use `ByModelUsage` from recorded `modelMetrics` or request usage; checkpoints
may have usage totals without a model breakdown. CLI prompt tokens include uncached
input plus cache reads and writes; VS Code input already includes cached tokens.
Model session counts can overlap, and AIU shares cover listed models only.
CLI model names cannot be used as filters (`session stats` has no `--model` flag).

The CLI Copilot Fusion panel and agent summaries use the `Fusion` object from
`session stats`. They distinguish resolved turns from turns and phases with
recorded usage, show AIU record coverage and incomplete identifiers, and do not
infer missing activity. Click the panel heading to collapse or expand it; it
starts expanded and retains its state across dashboard updates and view changes,
independently of Session activity. Rows may share turns or phases. Click a Phase
usage column heading to sort and click again to reverse; record count descending
is the default. AIU coverage sorts by the fraction of records reporting AIU;
unavailable AIU and undefined coverage stay last. Sorting applies to the rows
selected by Top, which ranks phase groups by record count. Set Top to 0 for all
groups. The preference persists across reloads and is shared between normal and
Fusion-only views. Older CLI builds omit the panel; use an updated CLI or the
canvas `source` runner to view it.

CLI `session stats` also reports `ASK_USER` (`AskUser` in JSON), and the CLI
canvas shows a User questions panel. Start/completion events are paired by
session, agent, and tool call identity; replayed events count once. Outcomes
distinguish answered, cancelled, failed, unresolved, and unknown. Only valid
answered pairs contribute to total/average/maximum wait in milliseconds.
`TimedAnswers` and `UntimedAnswers` expose missing timing; average/maximum are
null without timed answers. Elapsed tool time includes UI/transport overhead and
sums overlapping waits, not unique wall-clock idle time. Question starts are
selected by time bounds, and later completions still resolve them.
Session/directory scope applies; permission filters and Top do not. No
question/answer text is exported.
Older payloads without `AskUser` do not display invented question metrics.

CLI `PERMISSION_WAIT` (`PermissionWait` in JSON) also reports
request-to-completion elapsed time in the Permissions Summary panel, separately
from User questions. `HumanResponses` contains only recorded `human_response`
decisions. `NonHumanDecisions` and `UnknownSourceDecisions` keep other and
missing-source decision times separate; never infer human wait from result or
duration. Each group exposes completed/timed/untimed counts and
total/average/maximum milliseconds; average/maximum are null without timed
decisions. Invalid timing and unresolved requests have no inferred duration.
Replayed events count once by session/agent/request identity. All permission
filters, session/directory scope, and request start-time bounds apply; Top does
not. Later completions still resolve selected requests. Intervals include
UI/transport overhead and sum overlaps, not unique idle time. Older payloads
without this field omit the metrics.
VS Code Local harness debug logs do not independently identify ordinary permission
request/response waits; confirmation-tool or operation duration is not a substitute
for human approval wait.

VS Code `vscode stats` also reports `USER_QUESTIONS` (`UserQuestions` in JSON),
shown in the VS Code canvas's User questions panel. `Calls` counts completed
`vscode_askQuestions` tool invocations, not individual questions in a batch.
Outcomes distinguish answered, fully skipped, cancelled, failed, and unknown
calls. Partially skipped batches with an answer count as answered. Only
answered calls with valid recorded duration contribute to total/average/maximum
wait; missing timing is recorded in `UntimedAnswers`. Average/maximum remain
null without timed answers. In-flight questions are unavailable.
Directory/session/agent/tool filters and call start-time bounds apply; model
filters and Top do not. Agent filtering projects untruncated per-log metrics
locally, deduplicates shared logs, and counts each parent chat once. UI,
summaries, and Ask agent agree. Older datasets without `UserQuestions` omit the
panel rather than inventing zero counts. Elapsed tool duration includes
UI/transport overhead and sums overlapping intervals, not unique wall-clock
idle time. Question and answer text is not exported.
