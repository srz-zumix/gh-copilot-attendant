package copilotmetrics

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// BillingTeam contains the current visible members of an organization team.
type BillingTeam struct {
	ID     int64
	Slug   string
	Logins []string
}

type TeamBillingFetcher interface {
	CurrentBillingTeams(context.Context) ([]BillingTeam, error)
	CurrentBillingTeamMembers(context.Context, string) ([]string, error)
}

// CollectTeamBillingMemberships reads current memberships, not historical billing-month memberships.
// Any failed lookup aborts collection rather than treating its users as unassigned.
func CollectTeamBillingMemberships(ctx context.Context, ds *Dataset, f TeamBillingFetcher, progress io.Writer) error {
	if len(ds.UserBillings) == 0 {
		return ctx.Err()
	}
	if progress != nil {
		if _, err := fmt.Fprintln(progress, "Fetching current organization teams and members for billing..."); err != nil {
			return err
		}
	}
	teams, err := f.CurrentBillingTeams(ctx)
	if err != nil {
		return fmt.Errorf("list current organization teams: %w", err)
	}
	seen := make(map[int64]bool)
	var current []BillingTeam
	for _, team := range teams {
		if team.ID <= 0 || team.Slug == "" {
			return fmt.Errorf("current team response did not identify a team")
		}
		if seen[team.ID] {
			continue
		}
		seen[team.ID] = true
		team.Logins, err = f.CurrentBillingTeamMembers(ctx, team.Slug)
		if err != nil {
			return fmt.Errorf("list current members of team %q: %w", team.Slug, err)
		}
		for _, login := range team.Logins {
			if login == "" {
				return fmt.Errorf("current member response of team %q did not identify a user", team.Slug)
			}
		}
		current = append(current, team)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ds.CurrentBillingTeams = current
	ds.TeamBillingRetrievedAt = time.Now().UTC()
	return nil
}

// TeamBillingRow aggregates report users' amounts and personal budgets, not a configured team budget.
// Coverage counts distinguish known subtotals from complete sums.
type TeamBillingRow struct {
	TeamID        int64
	Slug          string
	Members       int
	GrossUsers    int
	NetUsers      int
	EndGrossUsers int
	EndNetUsers   int
	BudgetUsers   int
	Billing       UserBillingRow
	logins        []string
}

// UserBillingFilter retains all billing rows so HTML can apply Top after selecting a team.
type UserBillingFilter struct {
	Rows  []UserBillingRow
	Teams []BillingTeamFilter
	Top   int
}

type BillingTeamFilter struct {
	ID   int64
	Slug string
}

func buildUserBillingFilter(users []UserBillingRow, teams []TeamBillingRow, top int) *UserBillingFilter {
	filter := &UserBillingFilter{Rows: slices.Clone(users), Top: top}
	memberships := make(map[string][]int64)
	for _, team := range teams {
		if team.TeamID <= 0 {
			continue
		}
		filter.Teams = append(filter.Teams, BillingTeamFilter{ID: team.TeamID, Slug: team.Slug})
		for _, login := range team.logins {
			key := strings.ToLower(login)
			memberships[key] = append(memberships[key], team.TeamID)
		}
	}
	slices.SortFunc(filter.Teams, func(a, b BillingTeamFilter) int { return strings.Compare(a.Slug, b.Slug) })
	for i := range filter.Rows {
		filter.Rows[i].TeamIDs = memberships[strings.ToLower(filter.Rows[i].Login)]
	}
	return filter
}

func buildTeamBillings(billings []UserBillingInfo, teams []BillingTeam) []TeamBillingRow {
	hasEndMonth := slices.ContainsFunc(billings, func(user UserBillingInfo) bool { return user.EndMonth != nil })
	users := make(map[string]UserBillingInfo, len(billings))
	for _, billing := range billings {
		users[strings.ToLower(billing.Login)] = billing
	}
	assigned := make(map[string]bool)
	var rows []TeamBillingRow
	for _, team := range teams {
		row := TeamBillingRow{TeamID: team.ID, Slug: team.Slug}
		seen := make(map[string]bool)
		for _, login := range team.Logins {
			key := strings.ToLower(login)
			billing, ok := users[key]
			if !ok || seen[key] {
				continue
			}
			seen[key], assigned[key] = true, true
			row.add(billing)
		}
		if row.Members > 0 {
			row.finish(hasEndMonth)
			rows = append(rows, row)
		}
	}
	unassigned := TeamBillingRow{Slug: "No visible team"}
	for _, billing := range billings {
		key := strings.ToLower(billing.Login)
		if !assigned[key] {
			unassigned.add(billing)
			assigned[key] = true
		}
	}
	if unassigned.Members > 0 {
		unassigned.finish(hasEndMonth)
		rows = append(rows, unassigned)
	}
	slices.SortFunc(rows, func(a, b TeamBillingRow) int {
		x, y := a.Billing.BillingAmount, b.Billing.BillingAmount
		switch {
		case x != nil && y == nil:
			return -1
		case x == nil && y != nil:
			return 1
		case x != nil && y != nil && *x > *y:
			return -1
		case x != nil && y != nil && *x < *y:
			return 1
		default:
			if order := strings.Compare(a.Slug, b.Slug); order != 0 {
				return order
			}
			if a.TeamID < b.TeamID {
				return -1
			}
			if a.TeamID > b.TeamID {
				return 1
			}
			return 0
		}
	})
	return rows
}

func (r *TeamBillingRow) add(user UserBillingInfo) {
	add := func(sum **float64, count *int, value *float64) {
		if value == nil {
			return
		}
		if *sum == nil {
			*sum = new(float64)
		}
		**sum += *value
		(*count)++
	}
	r.Members++
	r.logins = append(r.logins, user.Login)
	add(&r.Billing.GrossBillingAmount, &r.GrossUsers, user.GrossAmount)
	add(&r.Billing.BillingAmount, &r.NetUsers, user.Amount)
	add(&r.Billing.SpendingLimitUSD, &r.BudgetUsers, user.SpendingLimit)
	r.Billing.BudgetSKUUnknown = r.Billing.BudgetSKUUnknown || user.SpendingLimit != nil && user.BudgetSKUUnknown
	if user.EndMonth != nil {
		add(&r.Billing.EndMonthGrossBillingAmount, &r.EndGrossUsers, user.EndMonth.GrossAmount)
		add(&r.Billing.EndMonthBillingAmount, &r.EndNetUsers, user.EndMonth.Amount)
	}
	if user.Status != "success" {
		r.Billing.FetchStatus = "partial"
	}
}

func (r *TeamBillingRow) finish(hasEndMonth bool) {
	if r.Billing.FetchStatus == "partial" || r.GrossUsers < r.Members || r.NetUsers < r.Members || r.BudgetUsers < r.Members ||
		hasEndMonth && (r.EndGrossUsers < r.Members || r.EndNetUsers < r.Members) {
		r.Billing.FetchStatus = "partial"
	} else {
		r.Billing.FetchStatus = "success"
	}
}
