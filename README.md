# gh-copilot-attendant

**Understand where your GitHub Copilot usage goes, and turn it into actionable reports.**

A GitHub CLI extension that brings local Copilot activity and organization or
enterprise usage metrics into your terminal, shareable reports, and an interactive
Copilot app dashboard. It also manages Copilot code review policies and
organization runner settings.

## Why gh-copilot-attendant?

- **See what consumes your usage.** Compare AIU, premium requests, and tokens by
  model and workspace, inspect main-agent and subagent activity, and explore
  explicitly recorded Copilot Fusion usage.
- **Understand agent interactions.** Review tool and permission activity,
  approval/denial outcomes by recorded Agent mode, and user-question
  and permission wait times.
- **Share insights beyond the metrics dashboard.** Turn organization or enterprise
  metrics into Markdown or self-contained HTML reports with trends and breakdowns.
  Publish them as GitHub issue artifacts when needed.
- **Explore visually with your agent.** Browse local usage in the Copilot app
  dashboard, click entries to filter, compare usage costs, and ask the agent to
  analyze the selected data.
- **Track AI credit spending.** View AI credit usage of an organization,
  enterprise, or user by model, product, or SKU, and check configured budgets
  with their consumed and remaining amounts.
- **Manage code review settings.** View and update organization or enterprise
  policies and organization runner configurations.
- **Approve trusted commands everywhere.** Use a Copilot CLI permission hook to
  allow or deny commands and tools in every session from one config file.

Local statistics use recorded logs; missing data is not treated as zero.
Organization and enterprise reports require access to the Copilot usage metrics
API and the enabled "Copilot usage metrics" policy.

## Installation

Install with the [GitHub CLI](https://cli.github.com/):

```sh
gh extension install srz-zumix/gh-copilot-attendant
```

Optionally, create a shorter alias:

```sh
gh alias set ca copilot-attendant
```

Then use `gh ca` in place of `gh copilot-attendant`.

## Shell completion

Completion is available for bash, zsh, fish, and PowerShell. Run
`gh copilot-attendant completion --help` for setup instructions.

## Get started

### billing

```sh
gh copilot-attendant billing ai-credit --org example-org --group-by model
gh copilot-attendant billing budget --org example-org --sku ai_credits
```

View this month's AI credit usage by model and the configured AI credit
budgets. The `GROSS %` column shows each row's share of gross spending after
filters. Without `--org`, the owner of the current repository is used
(`ai-credit` falls back to the owner as a user, which needs the `user` scope).
`ai-credit` also accepts `--enterprise` or `--user`, and `budget` also
accepts `--enterprise`. Amounts are in USD (1 AI credit = $0.01). The API does
not report the included AI credit allowance or its remaining amount; see the
[usage guide](docs/usage.md#billing-ai-credit) for periods and filters.

### copilot

```sh
gh copilot-attendant copilot extension install attendant-dashboard
```

Install the interactive dashboard for the current user (the default scope).
In the GitHub Copilot app, ask: "Open the Copilot attendant dashboard for all
sessions in the last 7 days."

Ask Copilot CLI to run read-only `git status` and `git diff` separately from
writes across repositories, without changing tool permissions:

```sh
gh copilot-attendant copilot instructions split-git-reads enable
```

See [the instruction controls](docs/usage.md#copilot-instructions-split-git-reads)
for checking, removing, or printing this instruction.

View or update Copilot code review policies and organization runner settings:

```sh
gh copilot-attendant copilot settings policy view --org example-org
gh copilot-attendant copilot settings policy set --org example-org --state enabled
gh copilot-attendant copilot settings runner view --org example-org
gh copilot-attendant copilot settings runner set --org example-org \
  --type labeled --labels self-hosted,linux
```

The `set` commands change live settings. Replace `example-org` with your
organization and review the [usage guide](docs/usage.md#copilot-settings-policy-set)
for permissions, enterprise policies, and runner inheritance.

### hook

Automatically approve selected Copilot CLI tools using rules in
`~/.config/gh-copilot-attendant/config.yaml`:

```yaml
hooks:
  permissionRequest:
    allow:
      tools: ["list_repositories"]
      scopedTools:
        - tools: ["view", "rg", "grep", "glob"]
          paths: ["/absolute/path/to/trusted/repo"]
        - tools: ["web_fetch"]
          currentRepository: true
          allowDespiteNativeDeny: true
```

Replace the example path with an existing directory to approve those read
tools only within that directory. The `web_fetch` rule approves HTTPS Web,
repository API, and raw file URLs for the Git `origin` fetch remote resolved
from the hook's `cwd`, including subdirectories and worktrees. Missing or
unresolvable origins are not automatically allowed. This is opt-in: hook URL
approvals can override native denials, and redirects are not restricted.

```sh
gh copilot-attendant hook install
```

The installer selects `preToolUse` for these rules or the gh, Git, and shell
display presets, and `permissionRequest` for ordinary command-only rules.
Mixed rules use `preToolUse` for all decisions. Other
`permissionRequest` hooks can prevent `preToolUse` approvals. Replacing an
existing hook requires `--force`; restart the session after installation.
Hook approvals can override native CLI denials, and scoped rules are not a
filesystem sandbox. See the
[usage guide](docs/usage.md#hook) for both modes and safety notes.

Unmatched rules produce no decision. Configuration or input errors emit a
progress warning and fall through to normal permission handling; this can also
skip explicitly configured deny rules. See the usage guide for failure limits.

Set `hooks.permissionRequest.allow.ghRead: true` to opt in to the built-in
`gh` read preset, with or without leading assignments. It checks supported
operations, flags, and explicit hosts without requiring individual command
rules. Explicit command rules remain independent and may be broader; see the
[usage guide](docs/usage.md#hook) for the preset's limits.

Set `hooks.permissionRequest.allow.gitRead: true` to opt in to supported Git
read operations. Only recognized command and option forms match; other forms
fall through. Git configuration and inherited environment can still run
programs or cause side effects, even for read operations.

Set `hooks.permissionRequest.allow.shellDisplay: true` to opt in to selected
forms of `basename`, `cat`, `cut`, `dirname`, `echo`, `find`, `head`, `jq`,
`ls`, `nl`, `printf`, `pwd`, `sed`, `sort`, `stat`, `tail`, `tr`, `uniq`, and
`wc`. File operands must resolve inside the session working directory or a
configured `allow.scopedTools.paths` root. `sort` may create temporary files
outside these roots. The preset is not a filesystem sandbox; see the
[usage guide](docs/usage.md#hook) for supported forms and limitations.

Leading Bash assignments can be ignored when matching existing command rules
for allowed commands. Assignment-bearing requests still restrict direct `gh`
commands to a conservative set of built-in read-only operations. The default
environment-variable allowlist permits GitHub token and display variables;
the optional denylist mode is broader and excludes common shell, Git, Go, proxy,
and runtime-control variables. `PATH` is never allowed. The preset and
assignment-bearing requests check explicit `gh` host targets against trusted
hosts, and assignment values are redacted from hook logs.
The denylist is not a safety boundary: unknown variables, allowed command
arguments, inherited environment, and subprocesses can change execution.
The hook does not expand variable references or inspect `gh` configuration,
credentials, proxies, or redirects; see the
[usage guide](docs/usage.md#hook) before enabling this policy.

On Linux and on macOS builds with cgo ACL support, hook evaluations are logged
locally by default. New no-decision records contain only sanitized metadata and
a fixed reason category; older hook versions did not record them. Use
`hook status --recent 7d` to summarize recent evaluations. A no-decision means
the call continued to normal permission handling, not that a human prompt
necessarily appeared. Set `hooks.logging.disabled: true` to turn logging off;
see the [usage guide](docs/usage.md#hook-status) for coverage and privacy
details.

```sh
gh copilot-attendant hook status --recent 7d
gh copilot-attendant hook disable    # ignore all rules without uninstalling
gh copilot-attendant hook enable     # apply the rules again
gh copilot-attendant hook uninstall  # remove the hook config file
```

`hook status --recent 7d` shows recent allow, deny, and no-decision evaluations
with sanitized reason categories. No-decision calls continue to the normal
permission flow; they are not proof that a human prompt appeared. Older hook
versions did not record these evaluations. See the
[usage guide](docs/usage.md#hook-status) for coverage and privacy details.

### metrics

```sh
gh copilot-attendant metrics report --org example-org \
  --format html --rich --output-dir ./copilot-metrics
```

Replace `example-org` with your organization to write a rich HTML report to
`./copilot-metrics/report.html`. By default, it uses the latest 28-day report
and excludes the per-user ranking. Enterprise reports use `--enterprise`
instead of `--org`.

For an enterprise-owned organization, keep metrics scoped to the organization
while reading enterprise-wide charges and budgets for users in the report:

```sh
gh copilot-attendant metrics report --org example-org --section user \
  --include-user-billing --billing-enterprise example-enterprise
```

Charges can include usage from other organizations in the enterprise. The table
shows amounts before and after discounts in USD for the month of the first
report day and, when different, the month of the last report day (month to date
while in progress). Each month's budget usage is the gross amount as a
percentage of the current budget. Use the enterprise slug from its URL. This
requires access to the enterprise billing APIs. When an individual AI credit
budget is unavailable, the report looks up the user's effective budget. If
GitHub does not identify its product, numbered notes below the table explain
the unknown SKU and estimated percentages. See
[metrics report usage](docs/usage.md#metrics-report) for details.

To add a separate team billing table using current visible memberships:

```sh
gh copilot-attendant metrics report --org example-org --section all \
  --include-user-billing --include-team-billing \
  --billing-enterprise example-enterprise --format html --rich
```

`--include-team-billing` is optional and requires organization metrics with
`--section team` or `--section all`. User billing remains independently optional.
Members counts users in the report, not the entire team. Each user's full
charges and personal budget count in every current team; totals overlap.
Usage percentages compare summed gross amounts with summed current personal
budgets, not a configured team budget. Missing values produce marked subtotals
and incomplete percentages are `n/a`. Teams are limited to those visible to
the caller; `No visible team` does not prove that a user belongs to no team.

Rich HTML also shows monthly Gross and Net as horizontal bars in
**By team (billing)**, using the same teams and order as the table.

With both billing flags, HTML adds a team selector to **By user (billing)**.
Select a current team, **All teams**, or **No visible team**. The filter applies
before selecting the first-month Net top users; column sorting reorders those
selected users. It requires JavaScript and does not change Markdown.
The HTML retains all report users' billing data to support filtering, even when
`--top` hides them. Do not treat `--top` as a privacy boundary.

To publish the report and maintain a history on a private or internal Pages
site, add `--pages` and specify an existing destination repository:

```sh
gh copilot-attendant metrics report --org example-org --format html --rich \
  --pages --repo example-org/private-reports
```

Pages publication requires an Organization-owned private or internal project
repository on GitHub Enterprise Cloud. It cannot be combined with issue
publication. See the [agent skill](skills/gh-copilot-attendant/SKILL.md) for
initialization, permissions, and privacy details.

### session

```sh
gh copilot-attendant session stats --period 7d
gh copilot-attendant session stats --period 7d --agent-mode plan
gh copilot-attendant session stats --period 7d --result denied
gh copilot-attendant session stats --period 7d --permission-mode assisted \
  --decision-source human_response --result approved --kind shell
gh copilot-attendant session stats --period 7d --sandbox applied
gh copilot-attendant session stats --period 7d --include-daily-usage --format json
```

Inspect the last seven days of local Copilot CLI activity in the current git
worktree (the default scope). Add `--all` to include every working directory.
Use `--format markdown` for Markdown tables or `--format json` for structured
output. The second command filters permission requests by their recorded Agent
mode and limits usage to sessions with a
matching request. Filter permission outcomes by exact result with `--result`;
the dashboard also filters permission requests by clicking Results or
Read-only/read-write rows. `--sandbox` filters by the recorded
sandbox outcome (`applied`, `not-applied`, or `unknown`).
The assisted example selects human-approved shell permission requests while
Assisted Permissions was enabled; it does not prove a safety review ran.
Command breakdowns contain identifiers, not full command lines.
Hook activity is reported separately from permission requests, including
recorded allow and deny decisions, output states, and coverage gaps. The
dashboard shows the tool shares for each decision and starts with its detail
tables collapsed. A missing log does not prove that no hooks ran; see the
[usage guide](docs/usage.md#session-stats) for scope and limitations.
The dashboard also shows sessions with recorded events by local date and hour;
this is not a continuous-activity measurement. When `--agent-mode` is selected,
the heatmap counts matching permission requests by request time. With `--sandbox`,
it counts completed executions by completion time instead. With both filters,
the execution must be linked to a request in a selected Agent mode.
The dashboard also graphs daily usage totals and model breakdowns for CLI and
VS Code logs; see the [usage guide](docs/usage.md#session-stats) for coverage
and snapshot limitations.

### vscode

```sh
gh copilot-attendant vscode stats --period 7d
gh copilot-attendant vscode stats --period 7d --sandbox applied
```

Inspect VS Code Copilot Chat Local harness activity for the current git worktree
over the last seven days. This log source supports stable VS Code on macOS only.
Both commands report how many terminal executions ran in a sandbox.
Locally recorded Copilot harness (Agent Host) sessions use `session stats` instead.

## Documentation

| Guide | What you will find |
| --- | --- |
| [Usage guide](docs/usage.md) | Full command usage, optional flags, defaults, filtering, and accounting details |
| [Dashboard guide](.github/extensions/attendant-dashboard/README.md) | Canvas requirements, queries, filters, and agent actions |
| [Agent skill](skills/gh-copilot-attendant/SKILL.md) | Guidance for agents using this extension |
| [Development](docs/development.md) | Local checks and updating the bundled dashboard matcher |
