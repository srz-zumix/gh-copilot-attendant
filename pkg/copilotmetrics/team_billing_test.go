package copilotmetrics

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeTeamBillingFetcher struct {
	teams   []BillingTeam
	members map[string][]string
	errTeam string
	calls   []string
}

func (f *fakeTeamBillingFetcher) CurrentBillingTeams(ctx context.Context) ([]BillingTeam, error) {
	f.calls = append(f.calls, "teams")
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.errTeam == "*" {
		return nil, errors.New("fixture inaccessible teams")
	}
	return f.teams, nil
}

func (f *fakeTeamBillingFetcher) CurrentBillingTeamMembers(ctx context.Context, slug string) ([]string, error) {
	f.calls = append(f.calls, slug)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.errTeam == slug {
		return nil, errors.New("fixture inaccessible members")
	}
	return f.members[slug], nil
}

func teamBillingFixture() *Dataset {
	users := []UserBillingInfo{
		{Login: "fixture-a", GrossAmount: new(12.0), Amount: new(2.0), SpendingLimit: new(20.0), Status: "success"},
		{Login: "fixture-b", GrossAmount: new(8.0), Amount: new(4.0), SpendingLimit: new(30.0), BudgetSKUUnknown: true, Status: "success"},
		{Login: "fixture-c", GrossAmount: new(0.0), Amount: new(0.0), SpendingLimit: new(0.0), Status: "success"},
	}
	for i := range users {
		users[i].PeriodStart, users[i].PeriodEnd = "2031-04-01", "2031-04-30"
		users[i].EndMonth = &UserBillingMonth{
			GrossAmount: new(float64(i+1) * 10), Amount: new(float64(i + 1)),
			PeriodStart: "2031-05-01", PeriodEnd: "2031-05-10", ToDate: true,
		}
	}
	return &Dataset{
		Days: []string{"2031-04-20", "2031-05-09"}, UserBillings: users, BillingEnterprise: "fixture-ent",
		CurrentBillingTeams: []BillingTeam{
			{ID: 91, Slug: "fixture-alpha", Logins: []string{"FIXTURE-A", "fixture-a", "fixture-b", "fixture-outsider"}},
			{ID: 92, Slug: "fixture-beta", Logins: []string{"fixture-b"}},
			{ID: 93, Slug: "fixture-empty"},
		},
		TeamBillingRetrievedAt: time.Date(2031, 5, 10, 1, 0, 0, 0, time.UTC),
	}
}

func TestTeamBillingSummary(t *testing.T) {
	ds := teamBillingFixture()
	for _, both := range []bool{false, true} {
		s := BuildSummary(ds, SummaryOptions{Sections: sections(SectionTeam, SectionUser), IncludeTeamBilling: true, IncludeUserBilling: both, Top: 1})
		require.Len(t, s.TeamBillings, 1)
		r := s.TeamBillings[0]
		assert.Equal(t, "fixture-alpha", r.Slug)
		assert.Equal(t, 2, r.Members)
		assert.Equal(t, 2, r.GrossUsers)
		assert.Equal(t, 2, r.BudgetUsers)
		assert.Equal(t, 20.0, *r.Billing.GrossBillingAmount)
		assert.Equal(t, 6.0, *r.Billing.BillingAmount)
		assert.Equal(t, 50.0, *r.Billing.SpendingLimitUSD)
		assert.Equal(t, 30.0, *r.Billing.EndMonthGrossBillingAmount)
		assert.Equal(t, 3.0, *r.Billing.EndMonthBillingAmount)
		assert.True(t, r.Billing.BudgetSKUUnknown)
		assert.Equal(t, "success", r.Billing.FetchStatus)
		assert.Equal(t, 2, s.Omitted["team-billing"])
		assert.Equal(t, "fixture-ent", s.BillingEnterprise)
		assert.Equal(t, "2031-04-01", s.BillingPeriodStart)
		require.NotNil(t, s.BillingEndMonth)
		assert.Equal(t, "2031-05-01", s.BillingEndMonth.Start)
		assert.Equal(t, ds.TeamBillingRetrievedAt, s.TeamBillingRetrievedAt)
		if both {
			require.Len(t, s.UserBillings, 1, "user top is independent of team aggregation")
			require.NotNil(t, s.UserBillingFilter)
			require.Len(t, s.UserBillingFilter.Rows, 3, "filter candidates must not be truncated by top")
			assert.Equal(t, 1, s.UserBillingFilter.Top)
			assert.Equal(t, []BillingTeamFilter{{ID: 91, Slug: "fixture-alpha"}, {ID: 92, Slug: "fixture-beta"}}, s.UserBillingFilter.Teams)
			assert.Equal(t, "fixture-b", s.UserBillingFilter.Rows[0].Login)
			assert.Equal(t, []int64{91, 92}, s.UserBillingFilter.Rows[0].TeamIDs, "multi-team users have both memberships once")
			assert.Equal(t, []int64{91}, s.UserBillingFilter.Rows[1].TeamIDs)
			assert.Empty(t, s.UserBillingFilter.Rows[2].TeamIDs, "no visible team has no real team IDs")
		} else {
			assert.Empty(t, s.UserBillings)
			assert.Nil(t, s.UserBillingFilter)
		}
	}
	s := BuildSummary(ds, SummaryOptions{Sections: sections(SectionTeam), IncludeTeamBilling: true})
	require.Len(t, s.TeamBillings, 3)
	assert.Equal(t, "fixture-beta", s.TeamBillings[1].Slug)
	assert.Equal(t, 4.0, *s.TeamBillings[1].Billing.BillingAmount, "multi-team members count in full in both teams")
	assert.Equal(t, "No visible team", s.TeamBillings[2].Slug)
	assert.Equal(t, 0.0, *s.TeamBillings[2].Billing.GrossBillingAmount)
	assert.Empty(t, BuildSummary(ds, SummaryOptions{Sections: sections(SectionTeam)}).TeamBillings)
	assert.Nil(t, BuildSummary(ds, SummaryOptions{Sections: sections(SectionTeam, SectionUser), IncludeUserBilling: true}).UserBillingFilter)
}

func TestTeamBillingMissingCoverage(t *testing.T) {
	ds := teamBillingFixture()
	ds.UserBillings[1].GrossAmount = nil
	ds.UserBillings[1].SpendingLimit = nil
	ds.UserBillings[1].EndMonth.Amount = nil
	ds.UserBillings[1].EndMonth.GrossAmount = nil
	ds.UserBillings[1].Status = "partial"
	rows := buildTeamBillings(ds.UserBillings, ds.CurrentBillingTeams)
	require.Len(t, rows, 3)
	r := rows[0]
	assert.Equal(t, 12.0, *r.Billing.GrossBillingAmount)
	assert.Equal(t, 6.0, *r.Billing.BillingAmount)
	assert.Equal(t, 20.0, *r.Billing.SpendingLimitUSD)
	assert.Equal(t, 10.0, *r.Billing.EndMonthGrossBillingAmount)
	assert.Equal(t, 1, r.GrossUsers)
	assert.Equal(t, 1, r.EndGrossUsers)
	assert.Equal(t, 1, r.EndNetUsers)
	assert.Equal(t, 1, r.BudgetUsers)
	assert.Equal(t, "partial", r.Billing.FetchStatus)
	assert.Nil(t, rows[1].Billing.GrossBillingAmount, "all missing is not zero")
	assert.Nil(t, rows[1].Billing.SpendingLimitUSD)
	ds = teamBillingFixture()
	ds.UserBillings[1].EndMonth.GrossAmount = nil
	ds.UserBillings[1].EndMonth.Amount = nil
	rows = buildTeamBillings(ds.UserBillings, ds.CurrentBillingTeams)
	assert.Equal(t, "partial", rows[0].Billing.FetchStatus, "successful empty end-month usage still makes the team subtotal incomplete")
}

func TestCollectTeamBillingMemberships(t *testing.T) {
	for _, fail := range []string{"", "*", "fixture-beta"} {
		t.Run("failure="+fail, func(t *testing.T) {
			ds := teamBillingFixture()
			f := &fakeTeamBillingFetcher{teams: append(ds.CurrentBillingTeams, ds.CurrentBillingTeams[0]), errTeam: fail, members: map[string][]string{
				"fixture-alpha": {"fixture-a"}, "fixture-beta": {"fixture-b"},
			}}
			ds.CurrentBillingTeams = nil
			ds.TeamBillingRetrievedAt = time.Time{}
			err := CollectTeamBillingMemberships(t.Context(), ds, f, nil)
			if fail != "" {
				require.ErrorContains(t, err, "fixture inaccessible")
				assert.Empty(t, ds.CurrentBillingTeams, "failed lookup is not a partial membership snapshot")
				assert.True(t, ds.TeamBillingRetrievedAt.IsZero())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []string{"teams", "fixture-alpha", "fixture-beta", "fixture-empty"}, f.calls)
			require.Len(t, ds.CurrentBillingTeams, 3, "duplicate team IDs are fetched only once")
			assert.Equal(t, []string{"fixture-a"}, ds.CurrentBillingTeams[0].Logins)
			assert.False(t, ds.TeamBillingRetrievedAt.IsZero())
		})
	}
	f := &fakeTeamBillingFetcher{}
	require.NoError(t, CollectTeamBillingMemberships(t.Context(), &Dataset{}, f, nil))
	assert.Empty(t, f.calls)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, CollectTeamBillingMemberships(ctx, teamBillingFixture(), f, nil), context.Canceled)
}
