package copilotmetrics

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
)

const (
	userBillingConcurrency = 5
	aiCreditBudgetSKU      = "ai_credits"
)

var billingEnterpriseSlugPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// UserBillingSource identifies the billing account for per-user charges and budgets.
type UserBillingSource struct {
	target             copilotbilling.Target
	enterpriseOverride bool
}

// ResolveUserBillingSource returns nil when per-user billing is not enabled.
func ResolveUserBillingSource(metrics gh.CopilotMetricsSource, sections SectionSet, enabled bool, enterprise *string) (*UserBillingSource, error) {
	return ResolveBillingSource(metrics, sections, enabled, false, enterprise)
}

// ResolveBillingSource returns nil when neither user nor team billing is enabled.
// An enterprise override keeps the metrics host and reads enterprise-wide billing.
func ResolveBillingSource(metrics gh.CopilotMetricsSource, sections SectionSet, enabled, teams bool, enterprise *string) (*UserBillingSource, error) {
	if teams {
		if metrics.Enterprise {
			return nil, fmt.Errorf("--include-team-billing requires organization metrics, not --enterprise")
		}
		if !sections.Has(SectionTeam) {
			return nil, fmt.Errorf("--include-team-billing requires --section team or --section all")
		}
	}
	include := enabled && sections.Has(SectionUser) || teams
	if enterprise != nil {
		if metrics.Enterprise {
			return nil, fmt.Errorf("--billing-enterprise requires --org, not --enterprise")
		}
		if !include {
			return nil, fmt.Errorf("--billing-enterprise requires --include-user-billing with --section user or --section all, or --include-team-billing with --section team")
		}
		if !billingEnterpriseSlugPattern.MatchString(*enterprise) {
			return nil, fmt.Errorf("--billing-enterprise must be an enterprise slug without a host or URL")
		}
	}
	if !include {
		return nil, nil
	}
	source := &UserBillingSource{
		target:             copilotbilling.Target{Repository: metrics.Owner, Scope: copilotbilling.ScopeOrganization},
		enterpriseOverride: enterprise != nil,
	}
	if enterprise != nil {
		source.target.Repository.Owner = *enterprise
	}
	if metrics.Enterprise || enterprise != nil {
		source.target.Scope = copilotbilling.ScopeEnterprise
	}
	return source, nil
}

// CollectUserBillings adds AI credit billing for the calendar month containing the first report day
// and, when different, the month containing the last report day.
// API failures are reported to progress and do not discard data obtained from the other endpoint.
func CollectUserBillings(ctx context.Context, ds *Dataset, service *copilotbilling.Service, source UserBillingSource, progress io.Writer) error {
	logins := userBillingLogins(ds.userReportDays())
	seen := make(map[string]bool, len(logins))
	for _, login := range logins {
		seen[strings.ToLower(login)] = true
	}
	if len(logins) == 0 {
		return nil
	}

	months, err := userBillingMonths(ds.StartDay(), ds.EndDay(), time.Now().UTC())
	if err != nil {
		return err
	}
	logProgress := func(format string, args ...any) {
		if progress != nil {
			_, _ = fmt.Fprintf(progress, format+"\n", args...)
		}
	}
	monthLabels := make([]string, len(months))
	for i, m := range months {
		monthLabels[i] = m.start.Format("2006-01")
	}
	logProgress("Fetching AI credit billing from %s for %d users (%s)...", source.target, len(logins), strings.Join(monthLabels, ", "))
	budgets, budgetErr := service.Budgets(ctx, source.target, copilotbilling.BudgetOptions{Scope: "user", SKU: aiCreditBudgetSKU})
	userBudgets := make(map[string]*gh.BillingBudget)
	if budgetErr != nil {
		if ctx.Err() == nil {
			logProgress("Warning: could not fetch user AI credit budgets (%s): %v", githubRequestStatus(budgetErr), budgetErr)
		}
	} else {
		for _, budget := range budgets.Budgets {
			if budget.GetBudgetScope() != "user" || budget.User == nil || budget.BudgetAmount == nil {
				continue
			}
			key := strings.ToLower(*budget.User)
			if seen[key] && userBudgets[key] == nil {
				userBudgets[key] = budget
			}
		}
	}

	details, err := fetchUserBillingDetails(ctx, service, source, logins, userBudgets, months)
	if err != nil {
		return err
	}
	type failure struct {
		operation string
		status    string
		count     int
		err       error
	}
	failures := make(map[string]failure)
	recordFailure := func(operation string, err error) string {
		status := githubRequestStatus(err)
		key := operation + " " + status
		f := failures[key]
		if f.count == 0 {
			f = failure{operation: operation, status: status, err: err}
		}
		f.count++
		failures[key] = f
		return status
	}
	if source.enterpriseOverride {
		ds.BillingEnterprise = source.target.Repository.Owner
	}
	ds.UserBillings = make([]UserBillingInfo, len(logins))
	for i, login := range logins {
		result := details[i]
		info := UserBillingInfo{
			Login: login, RetrievedAt: result.retrievedAt,
			PeriodStart: months[0].start.Format(dayLayout), PeriodEnd: months[0].end.Format(dayLayout), PeriodToDate: months[0].toDate,
		}
		if total := result.totals[0]; total != nil {
			info.Amount, info.GrossAmount = &total.NetAmount, &total.GrossAmount
		}
		if len(months) > 1 {
			endMonth := &UserBillingMonth{
				PeriodStart: months[1].start.Format(dayLayout),
				PeriodEnd:   months[1].end.Format(dayLayout),
				ToDate:      months[1].toDate,
			}
			if total := result.totals[1]; total != nil {
				endMonth.Amount, endMonth.GrossAmount = &total.NetAmount, &total.GrossAmount
			}
			info.EndMonth = endMonth
		}
		if budget := userBudgets[strings.ToLower(login)]; budget != nil {
			info.SpendingLimit = new(float64(*budget.BudgetAmount))
			info.EnforcementEnabled = budget.GetPreventFurtherUsage()
		} else if budget := result.effectiveBudget; budget != nil && (budget.SKU == "" || strings.EqualFold(budget.SKU, aiCreditBudgetSKU)) {
			info.SpendingLimit = new(float64(budget.AmountUSD))
			info.BudgetSKUUnknown = budget.SKU == ""
			info.EnforcementEnabled = budget.EnforcementEnabled
		}
		if result.budgetErr != nil {
			recordFailure("Effective user budget", result.budgetErr)
		}
		var usageStatus string
		usageFailed, usageSucceeded := false, false
		for m, usageErr := range result.usageErrs {
			if usageErr == nil {
				usageSucceeded = true
				continue
			}
			operation := "AI credit usage"
			if len(months) > 1 {
				operation += " (" + monthLabels[m] + ")"
			}
			status := recordFailure(operation, usageErr)
			if !usageFailed {
				usageStatus = status
			}
			usageFailed = true
		}
		switch {
		case usageFailed:
			info.Status = usageStatus
			if usageSucceeded || info.SpendingLimit != nil {
				info.Status = "partial"
			}
		case result.budgetErr != nil || (budgetErr != nil && info.SpendingLimit == nil):
			info.Status = "partial"
		case !slices.ContainsFunc(result.totals, func(total *copilotbilling.UsageTotal) bool { return total != nil }):
			info.Status = "no_usage"
		default:
			info.Status = "success"
		}
		ds.UserBillings[i] = info
	}
	for _, key := range slices.Sorted(maps.Keys(failures)) {
		f := failures[key]
		logProgress("Warning: %s failed for %d/%d users (%s): %v", f.operation, f.count, len(logins), f.status, f.err)
	}
	return nil
}

type userBillingMonth struct {
	start, end time.Time
	toDate     bool
}

// userBillingMonths returns the calendar month containing the first report day and,
// when different, the month containing the last report day. A month still in progress
// at now ends on the current UTC day.
func userBillingMonths(startDay, endDay string, now time.Time) ([]userBillingMonth, error) {
	var months []userBillingMonth
	for _, value := range []string{startDay, endDay} {
		day, err := time.Parse(dayLayout, value)
		if err != nil {
			return nil, fmt.Errorf("determine billing month: %w", err)
		}
		start := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
		if len(months) > 0 && months[0].start.Equal(start) {
			break
		}
		month := userBillingMonth{start: start, end: start.AddDate(0, 1, -1)}
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if !today.Before(start) && !today.After(month.end) {
			month.end, month.toDate = today, true
		}
		months = append(months, month)
	}
	return months, nil
}

type userBillingDetails struct {
	totals          []*copilotbilling.UsageTotal // aligned with the requested months
	usageErrs       []error                      // aligned with the requested months
	retrievedAt     time.Time
	effectiveBudget *copilotbilling.EffectiveUserBudget
	budgetErr       error
}

func fetchUserBillingDetails(ctx context.Context, service *copilotbilling.Service, source UserBillingSource, logins []string, userBudgets map[string]*gh.BillingBudget, months []userBillingMonth) ([]userBillingDetails, error) {
	results := make([]userBillingDetails, len(logins))
	runUserJobs(ctx, len(logins), userBillingConcurrency, func(i int) {
		login := logins[i]
		result := userBillingDetails{totals: make([]*copilotbilling.UsageTotal, len(months)), usageErrs: make([]error, len(months))}
		for m, month := range months {
			result.totals[m], result.usageErrs[m] = fetchUserBillingTotals(ctx, service, source, login, month.start)
		}
		result.retrievedAt = time.Now().UTC()
		if ctx.Err() == nil && source.target.Scope == copilotbilling.ScopeEnterprise && userBudgets[strings.ToLower(login)] == nil {
			result.effectiveBudget, result.budgetErr = service.EnterpriseEffectiveBudget(ctx, source.target, login)
		}
		results[i] = result
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// fetchUserBillingTotals returns nil without an error when the user had no usage items.
func fetchUserBillingTotals(ctx context.Context, service *copilotbilling.Service, source UserBillingSource, login string, month time.Time) (*copilotbilling.UsageTotal, error) {
	report, err := service.AICreditUsage(ctx, source.target, copilotbilling.UsageOptions{
		Year: month.Year(), Month: int(month.Month()), User: login,
	})
	switch {
	case err != nil:
		return nil, err
	case report == nil || report.UsageItems == nil:
		return nil, fmt.Errorf("AI credit usage response did not contain usage items")
	case report.User != nil && !strings.EqualFold(*report.User, login):
		return nil, fmt.Errorf("AI credit usage response did not match the requested user")
	case slices.ContainsFunc(report.UsageItems, func(item *gh.AICreditUsageItem) bool { return item != nil }):
		return new(copilotbilling.TotalUsage(report)), nil
	}
	return nil, nil
}

// userBillingLogins returns one login per user. Records with a positive UserID are grouped by ID
// and use the latest nonempty reported login so renamed accounts produce a single billing row;
// records without an ID fall back to case-insensitive login deduplication.
func userBillingLogins(users []UserDay) []string {
	type idLogin struct {
		login string
		day   string
	}
	byID := make(map[int64]*idLogin)
	var order []any
	seenLogin := make(map[string]bool)
	for _, user := range users {
		if user.Login == "" {
			continue
		}
		if user.UserID > 0 {
			cur, ok := byID[user.UserID]
			if !ok {
				byID[user.UserID] = &idLogin{login: user.Login, day: user.Day}
				order = append(order, user.UserID)
			} else if user.Day >= cur.day {
				cur.login, cur.day = user.Login, user.Day
			}
			continue
		}
		key := strings.ToLower(user.Login)
		if !seenLogin[key] {
			seenLogin[key] = true
			order = append(order, user.Login)
		}
	}
	logins := make([]string, 0, len(order))
	emitted := make(map[string]bool, len(order))
	for _, entry := range order {
		login, ok := entry.(string)
		if !ok {
			login = byID[entry.(int64)].login
		}
		key := strings.ToLower(login)
		if !emitted[key] {
			emitted[key] = true
			logins = append(logins, login)
		}
	}
	return logins
}
