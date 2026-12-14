package copilotmetrics

import (
	"context"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
)

// Family is a kind of usage metrics report.
type Family string

const (
	FamilyOrganization Family = "organization"
	FamilyUsers        Family = "users"
	FamilyRepositories Family = "repositories"
	FamilyUserTeams    Family = "user-teams"
)

// Sections returns the report sections derived from the family.
func (f Family) Sections() []Section {
	switch f {
	case FamilyOrganization:
		return []Section{SectionKPI, SectionTrend, SectionFeature, SectionLanguage, SectionModel, SectionIDE}
	case FamilyUsers:
		return []Section{SectionTeam, SectionUser}
	case FamilyRepositories:
		return []Section{SectionRepository}
	case FamilyUserTeams:
		return []Section{SectionTeam}
	}
	return nil
}

// Fetcher reads usage metrics reports for a single organization or enterprise.
type Fetcher interface {
	LatestMetrics(ctx context.Context) (*gh.CopilotLatestMetrics, error)
	DailyMetrics(ctx context.Context, day string) ([]*github.CopilotDailyMetrics, bool, error)
	LatestUserMetrics(ctx context.Context) (*gh.CopilotLatestUserMetrics, error)
	DailyUserMetrics(ctx context.Context, day string) ([]*github.CopilotUserDailyMetrics, bool, error)
	DailyRepositoryMetrics(ctx context.Context, day string) ([]*github.CopilotRepositoryDailyMetrics, bool, error)
	DailyUserTeamsMetrics(ctx context.Context, day string) ([]*github.CopilotUserTeamsDailyMetrics, bool, error)
	AccountTypeByID(ctx context.Context, id int64) (string, error)
}

const defaultFetchConcurrency = 4

// UserBillingInfo represents per-user billing data collected for a specific period.
type UserBillingInfo struct {
	Login            string
	Amount           *float64 // net charges in USD; nil if no amount was reported
	GrossAmount      *float64 // charges before discounts in USD; nil if no amount was reported
	SpendingLimit    *float64 // in USD; nil if no current user budget was available
	BudgetSKUUnknown bool     // effective budget was returned without a verified product
	Status           string
	PeriodStart      string // YYYY-MM-01
	PeriodEnd        string // last day of the month, or the retrieval day while the month is in progress
	PeriodToDate     bool   // the month had not ended when the charges were retrieved
	// EndMonth holds charges for the month containing the last report day when it differs
	// from the month containing the first report day; nil otherwise.
	EndMonth           *UserBillingMonth
	RetrievedAt        time.Time
	EnforcementEnabled bool // whether "stop usage when limit reached" is enabled
}

// UserBillingMonth represents AI credit charges for one additional calendar month.
type UserBillingMonth struct {
	Amount      *float64 // net charges in USD; nil if no amount was reported or the request failed
	GrossAmount *float64 // charges before discounts in USD; nil if no amount was reported or the request failed
	PeriodStart string   // YYYY-MM-01
	PeriodEnd   string   // last day of the month, or the retrieval day while the month is in progress
	ToDate      bool     // the month had not ended when the charges were retrieved
}

// CollectOptions controls which reports are collected.
type CollectOptions struct {
	Sections           SectionSet
	Period             Period
	IncludeTeamBilling bool
	// IncludeIDEActiveUsers fetches user reports only to aggregate IDE-specific active-user counts.
	IncludeIDEActiveUsers bool
	// Strict fails collection when any selected report is missing or has a mismatched window.
	Strict bool
	// Concurrency bounds parallel 1-day report requests. Values below 1 use 4.
	Concurrency int
	// Progress receives progress messages when not nil.
	Progress io.Writer
}

// Dataset is the raw collected data for a single window.
type Dataset struct {
	Period Period
	// Days are the days covered by the report window, in order.
	Days         []string
	OrgDays      []*github.CopilotDailyMetrics
	Users        []UserDay
	Repositories []*github.CopilotRepositoryDailyMetrics
	UserTeams    []*github.CopilotUserTeamsDailyMetrics
	UserBillings []UserBillingInfo // per-user billing data when user or team billing is enabled
	// BillingEnterprise is the override slug for an organization report, when set.
	BillingEnterprise      string
	CurrentBillingTeams    []BillingTeam
	TeamBillingRetrievedAt time.Time
	// Missing lists the days without a report per family.
	Missing  map[Family][]string
	Warnings []string

	ideMonthSupplement     *ideMonthSupplement
	organizationAccountIDs map[int64]bool
}

func (d *Dataset) userReportDays() []UserDay {
	if len(d.organizationAccountIDs) == 0 {
		return d.Users
	}
	return slices.DeleteFunc(slices.Clone(d.Users), func(user UserDay) bool {
		return d.organizationAccountIDs[user.UserID]
	})
}

// StartDay returns the first day of the window.
func (d *Dataset) StartDay() string {
	if len(d.Days) == 0 {
		return ""
	}
	return d.Days[0]
}

// EndDay returns the last day of the window.
func (d *Dataset) EndDay() string {
	if len(d.Days) == 0 {
		return ""
	}
	return d.Days[len(d.Days)-1]
}

func (d *Dataset) addMissing(f Family, days []string) {
	if len(days) == 0 {
		return
	}
	if d.Missing == nil {
		d.Missing = map[Family][]string{}
	}
	d.Missing[f] = append(d.Missing[f], days...)
	sort.Strings(d.Missing[f])
}

// Collect fetches the reports required by the selected sections.
func Collect(ctx context.Context, f Fetcher, opts CollectOptions) (*Dataset, error) {
	sections := opts.Sections
	if sections == nil {
		sections = DefaultSections()
	}
	ds := &Dataset{Period: opts.Period}
	needsUsers := sections.NeedsUsers() || opts.IncludeIDEActiveUsers
	progress := func(format string, args ...any) {
		if opts.Progress != nil {
			// Progress output is best-effort and must not abort collection.
			_, _ = fmt.Fprintf(opts.Progress, format+"\n", args...)
		}
	}

	if opts.Period.Latest {
		progress("Fetching the latest 28-day usage metrics report...")
		latest, err := f.LatestMetrics(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to get the latest usage metrics report: %w", err)
		}
		ds.Days = DayRange(latest.Window.StartDay, latest.Window.EndDay)
		if len(ds.Days) == 0 {
			return nil, fmt.Errorf("the latest usage metrics report has no valid window (start %q, end %q)", latest.Window.StartDay, latest.Window.EndDay)
		}
		ds.OrgDays = filterOrgDays(latest.DayTotals, ds.Days, &ds.Warnings)
		ds.addMissing(FamilyOrganization, missingDays(ds.Days, orgDaySet(ds.OrgDays)))

		if needsUsers {
			progress("Fetching the latest 28-day users usage metrics report...")
			users, err := f.LatestUserMetrics(ctx)
			if err != nil {
				return nil, fmt.Errorf("failed to get the latest users usage metrics report: %w", err)
			}
			if users.Window != latest.Window {
				msg := fmt.Sprintf("users report window %s..%s differs from the organization report window %s..%s; only days inside the organization window are used",
					users.Window.StartDay, users.Window.EndDay, latest.Window.StartDay, latest.Window.EndDay)
				if opts.Strict {
					return nil, fmt.Errorf("%s", msg)
				}
				ds.Warnings = append(ds.Warnings, msg)
				var unavailable []string
				for _, day := range ds.Days {
					if day < users.Window.StartDay || day > users.Window.EndDay {
						unavailable = append(unavailable, day)
					}
				}
				ds.addMissing(FamilyUsers, unavailable)
			}
			for _, r := range users.Records {
				if r != nil {
					ds.Users = append(ds.Users, UserDayFromPeriodic(r))
				}
			}
			ds.Users = filterUserDays(ds.Users, ds.Days, &ds.Warnings)
		}
	} else {
		ds.Days = append([]string(nil), opts.Period.Days...)
		if len(ds.Days) == 0 {
			return nil, fmt.Errorf("no days to report")
		}
		if sections.NeedsOrganizationLevel() {
			progress("Fetching %d daily usage metrics report(s)...", len(ds.Days))
			results, missing, err := fetchDaily(ctx, ds.Days, opts.Concurrency, f.DailyMetrics)
			if err != nil {
				return nil, fmt.Errorf("failed to get daily usage metrics reports: %w", err)
			}
			if len(missing) == len(ds.Days) {
				return nil, fmt.Errorf("no usage metrics reports were found for %s..%s; check that the Copilot usage metrics policy is enabled and the token has access", ds.StartDay(), ds.EndDay())
			}
			ds.OrgDays = filterOrgDays(results, ds.Days, &ds.Warnings)
			ds.addMissing(FamilyOrganization, missingDays(ds.Days, orgDaySet(ds.OrgDays)))
		}
		if needsUsers {
			progress("Fetching %d daily users usage metrics report(s)...", len(ds.Days))
			results, missing, err := fetchDaily(ctx, ds.Days, opts.Concurrency, f.DailyUserMetrics)
			if err != nil {
				return nil, fmt.Errorf("failed to get daily users usage metrics reports: %w", err)
			}
			for _, r := range results {
				if r != nil {
					ds.Users = append(ds.Users, UserDayFromDaily(r))
				}
			}
			ds.Users = filterUserDays(ds.Users, ds.Days, &ds.Warnings)
			ds.addMissing(FamilyUsers, missing)
		}
	}

	if sections.NeedsRepositories() {
		progress("Fetching %d daily repository usage metrics report(s)...", len(ds.Days))
		results, missing, err := fetchDaily(ctx, ds.Days, opts.Concurrency, f.DailyRepositoryMetrics)
		if err != nil {
			return nil, fmt.Errorf("failed to get daily repository usage metrics reports: %w", err)
		}
		ds.Repositories = filterRepositoryDays(results, ds.Days, &ds.Warnings)
		ds.addMissing(FamilyRepositories, missing)
	}
	if sections.NeedsUserTeams() {
		progress("Fetching %d daily user-teams report(s)...", len(ds.Days))
		results, missing, err := fetchDaily(ctx, ds.Days, opts.Concurrency, f.DailyUserTeamsMetrics)
		if err != nil {
			return nil, fmt.Errorf("failed to get daily user-teams reports: %w", err)
		}
		ds.UserTeams = filterUserTeamDays(results, ds.Days, &ds.Warnings)
		ds.addMissing(FamilyUserTeams, missing)
	}

	if opts.IncludeIDEActiveUsers {
		supplement, err := collectIDEMonthSupplement(ctx, f, ds, opts.Concurrency, progress)
		if err != nil {
			return nil, err
		}
		ds.ideMonthSupplement = supplement
	}

	if !sections.NeedsOrganizationLevel() {
		delete(ds.Missing, FamilyOrganization)
	}
	if opts.Strict {
		if ds.ideMonthSupplement != nil {
			ds.addMissing(FamilyUsers, ds.ideMonthSupplement.missingDays)
		}
		if len(ds.Missing) > 0 {
			return nil, fmt.Errorf("reports are missing: %s", describeMissing(ds.Missing))
		}
	}
	if sections.Has(SectionUser) || opts.IncludeTeamBilling {
		if err := classifyUserReportAccounts(ctx, f, ds, opts.Concurrency, progress); err != nil {
			return nil, fmt.Errorf("classify user report accounts: %w", err)
		}
	}
	return ds, nil
}

func classifyUserReportAccounts(ctx context.Context, f Fetcher, ds *Dataset, concurrency int, progress func(string, ...any)) error {
	var ids []int64
	seen := make(map[int64]bool)
	for _, user := range ds.Users {
		if user.UserID > 0 && !seen[user.UserID] {
			ids = append(ids, user.UserID)
			seen[user.UserID] = true
		}
	}
	if len(ids) == 0 {
		return ctx.Err()
	}
	progress("Checking account types for %d accounts in the users report...", len(ids))
	lookupCtx, stop := context.WithCancel(ctx)
	defer stop()
	types := make([]string, len(ids))
	failures := make([]error, len(ids))
	runUserJobs(lookupCtx, len(ids), concurrency, func(i int) {
		accountType, err := f.AccountTypeByID(lookupCtx, ids[i])
		if err != nil {
			failures[i] = err
			if githubRequestStatus(err) == "rate_limited" {
				stop()
			}
			return
		}
		types[i] = accountType
	})
	if err := ctx.Err(); err != nil {
		return err
	}

	organizations := make(map[int64]bool)
	var unknown int
	var firstErr error
	for i, accountType := range types {
		switch accountType {
		case "Organization":
			organizations[ids[i]] = true
		case "":
			unknown++
			if err := failures[i]; err != nil && (firstErr == nil || githubRequestStatus(err) == "rate_limited") {
				firstErr = err
			}
		}
	}
	ds.organizationAccountIDs = organizations
	if len(organizations) > 0 {
		progress("Excluded %d confirmed organization account(s) from per-user sections", len(organizations))
	}
	if unknown > 0 {
		note := fmt.Sprintf("GitHub account type could not be confirmed for %d account(s); those rows were kept in the per-user sections", unknown)
		ds.Warnings = append(ds.Warnings, note)
		if firstErr != nil {
			progress("Warning: %s: %v", note, firstErr)
		} else {
			progress("Warning: %s", note)
		}
	}
	return nil
}

func runUserJobs(ctx context.Context, count, concurrency int, work func(int)) {
	if concurrency < 1 {
		concurrency = defaultFetchConcurrency
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(concurrency, count) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				work(i)
			}
		})
	}
submit:
	for i := range count {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break submit
		}
	}
	close(jobs)
	wg.Wait()
}

func collectIDEMonthSupplement(ctx context.Context, f Fetcher, ds *Dataset, concurrency int, progress func(string, ...any)) (*ideMonthSupplement, error) {
	monthDays := calendarMonthDays(ds.EndDay())
	if len(monthDays) == 0 {
		return nil, fmt.Errorf("invalid report end day %q for the IDE active-user estimate", ds.EndDay())
	}
	inReport := daySet(ds.Days)
	supplement := &ideMonthSupplement{}
	for _, day := range monthDays {
		if !inReport[day] {
			supplement.days = append(supplement.days, day)
		}
	}
	if len(supplement.days) == 0 {
		return supplement, nil
	}

	progress("Fetching %d additional daily users report(s) for the IDE active-user estimate...", len(supplement.days))
	records, missing, err := fetchDaily(ctx, supplement.days, concurrency, f.DailyUserMetrics)
	if err != nil {
		return nil, fmt.Errorf("failed to get additional users reports for the IDE active-user estimate: %w", err)
	}
	supplement.missingDays = missing
	users := make([]UserDay, 0, len(records))
	for _, record := range records {
		if record != nil {
			users = append(users, UserDay{UserID: int64(record.UserID), Day: record.Day, IDEs: userIDEs(record.TotalsByIDE)})
		}
	}
	for _, user := range filterUserDays(users, supplement.days, &ds.Warnings) {
		if hasIDE(user.IDEs) {
			supplement.users = append(supplement.users, ideMonthUserDay{day: user.Day, userID: user.UserID})
		}
	}
	return supplement, nil
}

func describeMissing(missing map[Family][]string) string {
	families := make([]string, 0, len(missing))
	for f := range missing {
		families = append(families, string(f))
	}
	sort.Strings(families)
	parts := make([]string, 0, len(families))
	for _, f := range families {
		parts = append(parts, fmt.Sprintf("%s (%s)", f, strings.Join(missing[Family(f)], ", ")))
	}
	return strings.Join(parts, "; ")
}

// fetchDaily calls fetch for every day with bounded concurrency. It returns all records in day order
// and the days whose report was not found. The first error cancels the remaining requests.
func fetchDaily[T any](ctx context.Context, days []string, concurrency int, fetch func(context.Context, string) ([]T, bool, error)) ([]T, []string, error) {
	if concurrency < 1 {
		concurrency = defaultFetchConcurrency
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		records []T
		found   bool
	}
	results := make([]result, len(days))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var once sync.Once
	var firstErr error
	for i, day := range days {
		wg.Add(1)
		go func(i int, day string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			records, found, err := fetch(ctx, day)
			if err != nil {
				once.Do(func() {
					firstErr = fmt.Errorf("%s: %w", day, err)
					cancel()
				})
				return
			}
			results[i] = result{records: records, found: found}
		}(i, day)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var all []T
	var missing []string
	for i, r := range results {
		if !r.found {
			missing = append(missing, days[i])
			continue
		}
		all = append(all, r.records...)
	}
	return all, missing, nil
}

func daySet(days []string) map[string]bool {
	set := make(map[string]bool, len(days))
	for _, d := range days {
		set[d] = true
	}
	return set
}

func orgDaySet(records []*github.CopilotDailyMetrics) map[string]bool {
	set := map[string]bool{}
	for _, r := range records {
		set[r.Day] = true
	}
	return set
}

func missingDays(days []string, present map[string]bool) []string {
	var missing []string
	for _, d := range days {
		if !present[d] {
			missing = append(missing, d)
		}
	}
	return missing
}

func outsideWarning(warnings *[]string, family Family, n int) {
	if n > 0 {
		*warnings = append(*warnings, fmt.Sprintf("%d %s record(s) outside the report window were ignored", n, family))
	}
}

func duplicateWarning(warnings *[]string, family Family, n int) {
	if n > 0 {
		*warnings = append(*warnings, fmt.Sprintf("%d duplicate %s record(s) were ignored", n, family))
	}
}

// filterOrgDays keeps one record per day inside the window, sorted by day.
func filterOrgDays(records []*github.CopilotDailyMetrics, days []string, warnings *[]string) []*github.CopilotDailyMetrics {
	window := daySet(days)
	seen := map[string]bool{}
	var out []*github.CopilotDailyMetrics
	outside, dup := 0, 0
	for _, r := range records {
		if r == nil {
			continue
		}
		if !window[r.Day] {
			outside++
			continue
		}
		if seen[r.Day] {
			dup++
			continue
		}
		seen[r.Day] = true
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	outsideWarning(warnings, FamilyOrganization, outside)
	duplicateWarning(warnings, FamilyOrganization, dup)
	return out
}

// filterUserDays keeps one record per (user ID, day) inside the window.
func filterUserDays(records []UserDay, days []string, warnings *[]string) []UserDay {
	window := daySet(days)
	type key struct {
		id  int64
		day string
	}
	seen := map[key]bool{}
	var out []UserDay
	outside, dup := 0, 0
	for _, r := range records {
		if !window[r.Day] {
			outside++
			continue
		}
		k := key{r.UserID, r.Day}
		if seen[k] {
			dup++
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	outsideWarning(warnings, FamilyUsers, outside)
	duplicateWarning(warnings, FamilyUsers, dup)
	return out
}

// filterRepositoryDays keeps one record per (repository ID, day) inside the window.
func filterRepositoryDays(records []*github.CopilotRepositoryDailyMetrics, days []string, warnings *[]string) []*github.CopilotRepositoryDailyMetrics {
	window := daySet(days)
	type key struct {
		id  int64
		day string
	}
	seen := map[key]bool{}
	var out []*github.CopilotRepositoryDailyMetrics
	outside, dup := 0, 0
	for _, r := range records {
		if r == nil {
			continue
		}
		if !window[r.Day] {
			outside++
			continue
		}
		k := key{r.RepoID, r.Day}
		if seen[k] {
			dup++
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	outsideWarning(warnings, FamilyRepositories, outside)
	duplicateWarning(warnings, FamilyRepositories, dup)
	return out
}

// filterUserTeamDays keeps one record per (user ID, team ID, day) inside the window.
func filterUserTeamDays(records []*github.CopilotUserTeamsDailyMetrics, days []string, warnings *[]string) []*github.CopilotUserTeamsDailyMetrics {
	window := daySet(days)
	type key struct {
		user, team int64
		day        string
	}
	seen := map[key]bool{}
	var out []*github.CopilotUserTeamsDailyMetrics
	outside, dup := 0, 0
	for _, r := range records {
		if r == nil {
			continue
		}
		if !window[r.Day] {
			outside++
			continue
		}
		k := key{r.UserID, r.TeamID, r.Day}
		if seen[k] {
			dup++
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	outsideWarning(warnings, FamilyUserTeams, outside)
	duplicateWarning(warnings, FamilyUserTeams, dup)
	return out
}
