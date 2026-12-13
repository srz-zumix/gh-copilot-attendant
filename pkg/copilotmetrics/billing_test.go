package copilotmetrics

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
	"github.com/srz-zumix/go-gh-extension/pkg/gh/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fixtureBillingPath = "/organizations/fixture-org/settings/billing/"

func fixtureBillingMetricsSource() gh.CopilotMetricsSource {
	return gh.CopilotMetricsSource{Owner: repository.Repository{Host: "code.example.test", Owner: "fixture-org"}}
}

func newUserBillingTestService(t *testing.T, handler http.HandlerFunc) *copilotbilling.Service {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	base := server.URL + "/"
	api, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&base, nil))
	require.NoError(t, err)
	sharedClient, err := client.NewClient(api)
	require.NoError(t, err)
	return copilotbilling.NewService(func(repository.Repository) (*gh.GitHubClient, error) { return sharedClient, nil })
}

func fixtureUserBillingSource(t *testing.T, enterprise *string) UserBillingSource {
	t.Helper()
	source, err := ResolveBillingSource(fixtureBillingMetricsSource(), SectionSet{SectionUser: true}, true, false, enterprise)
	require.NoError(t, err)
	require.NotNil(t, source)
	return *source
}

func TestResolveBillingSource(t *testing.T) {
	userSections := SectionSet{SectionUser: true}
	for _, tt := range []struct {
		name       string
		enterprise bool
		enabled    bool
		teams      bool
		sections   SectionSet
		override   *string
		wantOwner  string
		wantScope  copilotbilling.Scope
		wantErr    string
	}{
		{name: "disabled", sections: userSections},
		{name: "no user section", enabled: true},
		{name: "organization unchanged", enabled: true, sections: userSections, wantOwner: "fixture-org", wantScope: copilotbilling.ScopeOrganization},
		{name: "enterprise unchanged", enterprise: true, enabled: true, sections: userSections, wantOwner: "fixture-ent", wantScope: copilotbilling.ScopeEnterprise},
		{name: "enterprise override", enabled: true, sections: userSections, override: new("fixture-ent"), wantOwner: "fixture-ent", wantScope: copilotbilling.ScopeEnterprise},
		{name: "enterprise report with override", enterprise: true, enabled: true, sections: userSections, override: new("fixture-ent"), wantErr: "requires --org"},
		{name: "without billing opt-in", sections: userSections, override: new("fixture-ent"), wantErr: "requires --include-user-billing"},
		{name: "without user section", enabled: true, override: new("fixture-ent"), wantErr: "with --section user or --section all"},
		{name: "host prefix", enabled: true, sections: userSections, override: new("code.example.test/fixture-ent"), wantErr: "must be an enterprise slug"},
		{name: "empty override", enabled: true, sections: userSections, override: new(""), wantErr: "must be an enterprise slug"},
		{name: "team only", teams: true, sections: sections(SectionTeam), wantOwner: "fixture-org", wantScope: copilotbilling.ScopeOrganization},
		{name: "team enterprise billing", teams: true, sections: sections(SectionTeam), override: new("fixture-ent"), wantOwner: "fixture-ent", wantScope: copilotbilling.ScopeEnterprise},
		{name: "both tables", teams: true, enabled: true, sections: sections(SectionTeam, SectionUser), wantOwner: "fixture-org", wantScope: copilotbilling.ScopeOrganization},
		{name: "team without section", teams: true, sections: userSections, wantErr: "requires --section team"},
		{name: "team enterprise metrics", teams: true, enterprise: true, sections: sections(SectionTeam), wantErr: "requires organization metrics"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			metrics := fixtureBillingMetricsSource()
			if tt.enterprise {
				metrics.Enterprise = true
				metrics.Owner.Owner = "fixture-ent"
			}
			source, err := ResolveBillingSource(metrics, tt.sections, tt.enabled, tt.teams, tt.override)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantOwner == "" {
				assert.Nil(t, source)
				return
			}
			require.NotNil(t, source)
			assert.Equal(t, copilotbilling.Target{
				Repository: repository.Repository{Host: metrics.Owner.Host, Owner: tt.wantOwner},
				Scope:      tt.wantScope,
			}, source.target)
		})
	}
}

func TestCollectUserBillingsFromOwningEnterprise(t *testing.T) {
	const endpoint = "/enterprises/fixture-ent/settings/billing/"
	var budgetCalls, effectiveCalls, usageCalls atomic.Int32
	service := newUserBillingTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case endpoint + "budgets":
			assert.False(t, q.Has("organization"))
			if login := q.Get("user"); login != "" {
				effectiveCalls.Add(1)
				assert.Equal(t, "fixture-mismatch", login, "configured individual budgets need no extra request")
				assert.False(t, q.Has("scope"))
				assert.Equal(t, "1", q.Get("page"))
				_, _ = fmt.Fprint(w, `{"user":"FIXTURE-MISMATCH","budgets":[],"has_next_page":true,
					"effective_budget":{"id":"fixture-budget","budget_amount":75,"consumed_amount":1.25}}`)
				return
			}
			budgetCalls.Add(1)
			assert.Equal(t, "user", q.Get("scope"))
			_, _ = fmt.Fprint(w, `{"budgets":[
				{"budget_scope":"user","user":"fixture-member","budget_product_sku":"ai_credits","budget_amount":40},
				{"budget_scope":"user","user":"fixture-denied","budget_product_sku":"ai_credits","budget_amount":20},
				{"budget_scope":"user","user":"fixture-outsider","budget_product_sku":"ai_credits","budget_amount":30}
			]}`)
		case endpoint + "ai_credit/usage":
			usageCalls.Add(1)
			if !assert.False(t, q.Has("organization"), "enterprise per-user usage must not include an organization filter") {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"message":"Fixture rejects combined user and organization filters"}`)
				return
			}
			assert.Equal(t, "2031", q.Get("year"))
			assert.Equal(t, "4", q.Get("month"))
			switch q.Get("user") {
			case "fixture-member":
				_, _ = fmt.Fprint(w, `{"enterprise":"fixture-ent","user":"FIXTURE-MEMBER","usageItems":[{"netAmount":2.50},{"netAmount":1.25}]}`)
			case "fixture-mismatch":
				_, _ = fmt.Fprint(w, `{"enterprise":"fixture-ent","user":"fixture-other-user","usageItems":[{"netAmount":25}]}`)
			case "fixture-denied":
				w.WriteHeader(http.StatusForbidden)
				_, _ = fmt.Fprint(w, `{"message":"Fixture cannot view enterprise billing"}`)
			default:
				t.Errorf("unexpected usage filter %q", q.Get("user"))
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected billing path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ds := &Dataset{
		Days:                   []string{"2031-04-02"},
		Users:                  []UserDay{{Login: "fixture-member"}, {Login: "fixture-mismatch"}, {Login: "fixture-denied"}, {UserID: 125, Login: "fixture-org"}},
		organizationAccountIDs: map[int64]bool{125: true},
	}
	var stderr bytes.Buffer
	require.NoError(t, CollectUserBillings(t.Context(), ds, service, fixtureUserBillingSource(t, new("fixture-ent")), &stderr))
	assert.Equal(t, int32(1), budgetCalls.Load())
	assert.Equal(t, int32(1), effectiveCalls.Load())
	assert.Equal(t, int32(3), usageCalls.Load())
	assert.Contains(t, stderr.String(), "did not match the requested user")
	assert.Contains(t, stderr.String(), "Fixture cannot view enterprise billing")

	s := BuildSummary(ds, SummaryOptions{Sections: SectionSet{SectionUser: true}, IncludeUserBilling: true})
	assert.Equal(t, "fixture-ent", s.BillingEnterprise)
	require.Len(t, s.UserBillings, 3)
	member, denied, mismatch := s.UserBillings[0], s.UserBillings[1], s.UserBillings[2]
	assert.Equal(t, "fixture-member", member.Login)
	assert.Equal(t, "$3.75", member.BillingAmountUSD)
	assert.Equal(t, "success", member.FetchStatus)
	require.NotNil(t, member.SpendingLimitUSD)
	assert.Equal(t, 40.0, *member.SpendingLimitUSD)
	assert.Equal(t, "fixture-denied", denied.Login)
	assert.Equal(t, "partial", denied.FetchStatus)
	assert.Nil(t, denied.BillingAmount)
	require.NotNil(t, denied.SpendingLimitUSD)
	assert.Equal(t, 20.0, *denied.SpendingLimitUSD)
	assert.Equal(t, "fixture-mismatch", mismatch.Login)
	assert.Nil(t, mismatch.BillingAmount)
	require.NotNil(t, mismatch.SpendingLimitUSD)
	assert.Equal(t, 75.0, *mismatch.SpendingLimitUSD)
	assert.True(t, mismatch.BudgetSKUUnknown)
	assert.Equal(t, "partial", mismatch.FetchStatus)
}

func TestCollectUserBillingsRecoversFromEnterpriseBudgetListFailure(t *testing.T) {
	const endpoint = "/enterprises/fixture-ent/settings/billing/"
	service := newUserBillingTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case endpoint + "budgets":
			q := r.URL.Query()
			assert.Equal(t, "1", q.Get("page"))
			switch q.Get("user") {
			case "":
				w.WriteHeader(http.StatusForbidden)
				_, _ = fmt.Fprint(w, `{"message":"Fixture cannot list configured budgets"}`)
			case "fixture-zero":
				_, _ = fmt.Fprint(w, `{"user":"fixture-zero","has_next_page":true,
					"budgets":[{"id":"fixture-match","budget_product_sku":"ai_credits","budget_amount":25}],
					"effective_budget":{"id":"fixture-match","budget_amount":0}}`)
			case "fixture-other-sku":
				_, _ = fmt.Fprint(w, `{"user":"fixture-other-sku","budgets":[{"id":"fixture-match","budget_product_sku":"premium_requests"}],
					"effective_budget":{"id":"fixture-match","budget_amount":22}}`)
			case "fixture-wrong-user":
				_, _ = fmt.Fprint(w, `{"user":"fixture-unrelated","budgets":[],"effective_budget":{"id":"fixture-match","budget_amount":50}}`)
			default:
				t.Errorf("unexpected budget query %s", r.URL.RawQuery)
				w.WriteHeader(http.StatusBadRequest)
			}
		case endpoint + "ai_credit/usage":
			_, _ = fmt.Fprint(w, `{"usageItems":[{"netAmount":2.25}]}`)
		default:
			t.Errorf("unexpected billing path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ds := &Dataset{
		Days:  []string{"2031-04-02"},
		Users: []UserDay{{Login: "fixture-zero"}, {Login: "fixture-other-sku"}, {Login: "fixture-wrong-user"}},
	}
	var stderr bytes.Buffer
	require.NoError(t, CollectUserBillings(t.Context(), ds, service, fixtureUserBillingSource(t, new("fixture-ent")), &stderr))
	require.Len(t, ds.UserBillings, 3)
	zero, otherSKU, wrongUser := ds.UserBillings[0], ds.UserBillings[1], ds.UserBillings[2]
	require.NotNil(t, zero.SpendingLimit)
	assert.Zero(t, *zero.SpendingLimit)
	assert.False(t, zero.BudgetSKUUnknown)
	assert.Equal(t, "success", zero.Status)
	assert.Nil(t, otherSKU.SpendingLimit)
	assert.Nil(t, wrongUser.SpendingLimit)
	require.NotNil(t, wrongUser.Amount)
	assert.Equal(t, 2.25, *wrongUser.Amount)
	assert.Equal(t, "partial", wrongUser.Status)
	assert.Contains(t, stderr.String(), "could not fetch user AI credit budgets (forbidden)")
	assert.Contains(t, stderr.String(), "Effective user budget failed for 1/3 users (error)")
	assert.Contains(t, stderr.String(), "did not match the requested user")
}

func TestCollectUserBillingsKeepsBudgetsWhenUsageFails(t *testing.T) {
	var budgetCalls, usageCalls atomic.Int32
	service := newUserBillingTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case fixtureBillingPath + "budgets":
			budgetCalls.Add(1)
			assert.Equal(t, "user", q.Get("scope"))
			assert.False(t, q.Has("user"))
			switch q.Get("page") {
			case "1":
				_, _ = fmt.Fprint(w, `{"has_next_page":true,"budgets":[
					{"budget_scope":"user","user":"fixture-denied","budget_product_sku":"premium_requests","budget_amount":16},
					{"budget_scope":"user","user":"fixture-other","budget_product_sku":"ai_credits","budget_amount":17},
					{"budget_scope":"multi_user_customer","user":"fixture-empty","budget_product_sku":"ai_credits","budget_amount":18}
				]}`)
			case "2":
				_, _ = fmt.Fprint(w, `{"budgets":[
					{"budget_scope":"user","user":"FIXTURE-DENIED","budget_product_sku":"ai_credits","budget_amount":40,"prevent_further_usage":true},
					{"budget_scope":"user","user":"fixture-zero","budget_product_sku":"ai_credits","budget_amount":0}
				]}`)
			default:
				t.Errorf("unexpected budget page %q", q.Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		case fixtureBillingPath + "ai_credit/usage":
			usageCalls.Add(1)
			assert.Equal(t, "2032", q.Get("year"))
			march := q.Get("month") == "3"
			assert.Contains(t, []string{"2", "3"}, q.Get("month"))
			assert.False(t, q.Has("day"))
			assert.False(t, q.Has("organization"))
			switch q.Get("user") {
			case "fixture-denied":
				if march {
					w.WriteHeader(http.StatusForbidden)
					_, _ = fmt.Fprint(w, `{"message":"Fixture cannot view billing usage"}`)
					return
				}
				_, _ = fmt.Fprint(w, `{"usageItems":[{"grossAmount":1.25,"discountAmount":0.25,"netAmount":1.00}]}`)
			case "fixture-zero":
				if march {
					_, _ = fmt.Fprint(w, `{"usageItems":[
						{"grossAmount":2.25,"discountAmount":1.75,"netAmount":0.50},
						{"grossAmount":3.75,"discountAmount":2.75,"netAmount":1.00}
					]}`)
					return
				}
				_, _ = fmt.Fprint(w, `{"usageItems":[{"grossAmount":2.50,"discountAmount":2.50,"netAmount":0}]}`)
			case "fixture-empty":
				_, _ = fmt.Fprint(w, `{"usageItems":[]}`)
			default:
				t.Errorf("unexpected usage filter %q", q.Get("user"))
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ds := &Dataset{
		Days: []string{"2032-02-28", "2032-02-29", "2032-03-01"},
		Users: []UserDay{
			{UserID: 101, Login: "fixture-denied"},
			{UserID: 102, Day: "2032-03-01", Login: "fixture-zero"},
			{UserID: 102, Day: "2032-02-28", Login: "FIXTURE-ZERO"},
			{UserID: 103, Login: "fixture-empty"},
		},
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	require.NoError(t, CollectUserBillings(ctx, ds, service, fixtureUserBillingSource(t, nil), &stderr))
	assert.Equal(t, int32(2), budgetCalls.Load(), "one paginated budget listing for all users")
	assert.Equal(t, int32(6), usageCalls.Load(), "one usage request per unique login and billing month")
	assert.Contains(t, stderr.String(), "for 3 users (2032-02, 2032-03)")
	assert.Contains(t, stderr.String(), "AI credit usage (2032-03) failed for 1/3 users (forbidden)")
	assert.Contains(t, stderr.String(), "Fixture cannot view billing usage")

	s := BuildSummary(ds, SummaryOptions{Sections: SectionSet{SectionUser: true}, IncludeUserBilling: true})
	assert.Equal(t, "2032-02-01", s.BillingPeriodStart)
	assert.Equal(t, "2032-02-29", s.BillingPeriodEnd)
	assert.Equal(t, &BillingMonth{Start: "2032-03-01", End: "2032-03-31"}, s.BillingEndMonth)
	require.Len(t, s.UserBillings, 3)
	denied, zero, empty := s.UserBillings[0], s.UserBillings[1], s.UserBillings[2]
	assert.Equal(t, "fixture-denied", denied.Login, "the first month's net amount still determines the ranking")
	assert.Equal(t, new(1.0), denied.BillingAmount)
	assert.Equal(t, new(1.25), denied.GrossBillingAmount)
	assert.Nil(t, denied.EndMonthBillingAmount)
	assert.Nil(t, denied.EndMonthGrossBillingAmount)
	assert.Equal(t, new(40.0), denied.SpendingLimitUSD)
	assert.True(t, denied.EnforcementEnabled)
	assert.Equal(t, "partial", denied.FetchStatus)
	assert.Equal(t, "fixture-zero", zero.Login)
	assert.Equal(t, "$0.00", zero.BillingAmountUSD)
	assert.Equal(t, new(2.5), zero.GrossBillingAmount)
	assert.Equal(t, new(1.5), zero.EndMonthBillingAmount)
	assert.Equal(t, new(6.0), zero.EndMonthGrossBillingAmount)
	assert.Equal(t, "success", zero.FetchStatus)
	require.NotNil(t, zero.SpendingLimitUSD)
	assert.Zero(t, *zero.SpendingLimitUSD)
	assert.Equal(t, "fixture-empty", empty.Login)
	assert.Nil(t, empty.BillingAmount)
	assert.Nil(t, empty.GrossBillingAmount)
	assert.Nil(t, empty.EndMonthBillingAmount)
	assert.Nil(t, empty.EndMonthGrossBillingAmount)
	assert.Nil(t, empty.SpendingLimitUSD)
	assert.Equal(t, "no_usage", empty.FetchStatus)
	assert.Empty(t, s.Warnings, "raw API errors should not be included in shareable reports")

	top := BuildSummary(ds, SummaryOptions{Sections: SectionSet{SectionUser: true}, IncludeUserBilling: true, Top: 1})
	require.Len(t, top.UserBillings, 1)
	assert.Equal(t, denied.Login, top.UserBillings[0].Login)
}

func TestUserBillingMonths(t *testing.T) {
	now := time.Date(2031, 5, 10, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		start, end string
		want       []userBillingMonth
	}{
		{
			name: "single completed month", start: "2031-03-02", end: "2031-03-29",
			want: []userBillingMonth{{start: time.Date(2031, 3, 1, 0, 0, 0, 0, time.UTC), end: time.Date(2031, 3, 31, 0, 0, 0, 0, time.UTC)}},
		},
		{
			name: "end month in progress", start: "2031-04-12", end: "2031-05-09",
			want: []userBillingMonth{
				{start: time.Date(2031, 4, 1, 0, 0, 0, 0, time.UTC), end: time.Date(2031, 4, 30, 0, 0, 0, 0, time.UTC)},
				{start: time.Date(2031, 5, 1, 0, 0, 0, 0, time.UTC), end: time.Date(2031, 5, 10, 0, 0, 0, 0, time.UTC), toDate: true},
			},
		},
		{
			name: "single month in progress", start: "2031-05-01", end: "2031-05-09",
			want: []userBillingMonth{{start: time.Date(2031, 5, 1, 0, 0, 0, 0, time.UTC), end: time.Date(2031, 5, 10, 0, 0, 0, 0, time.UTC), toDate: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := userBillingMonths(tt.start, tt.end, now)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	_, err := userBillingMonths("", "", now)
	assert.Error(t, err)
}

func TestCollectUserBillingsKeepsUsageWhenBudgetListFails(t *testing.T) {
	service := newUserBillingTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case fixtureBillingPath + "budgets":
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"message":"Fixture cannot list budgets"}`)
		case fixtureBillingPath + "ai_credit/usage":
			_, _ = fmt.Fprint(w, `{"usageItems":[{"netAmount":3.25},{"netAmount":1}]}`)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ds := &Dataset{Days: []string{"2031-04-02"}, Users: []UserDay{{Login: "fixture-member"}}}
	var stderr bytes.Buffer
	require.NoError(t, CollectUserBillings(t.Context(), ds, service, fixtureUserBillingSource(t, nil), &stderr))
	require.Len(t, ds.UserBillings, 1)
	row := ds.UserBillings[0]
	require.NotNil(t, row.Amount)
	assert.Equal(t, 4.25, *row.Amount)
	assert.Nil(t, row.SpendingLimit)
	assert.Equal(t, "partial", row.Status)
	assert.Contains(t, stderr.String(), "could not fetch user AI credit budgets (forbidden)")
	assert.Contains(t, stderr.String(), "Fixture cannot list budgets")
}

func TestCollectUserBillingsAllUsageRequestsFailWithoutProgressWriter(t *testing.T) {
	service := newUserBillingTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fixtureBillingPath+"budgets" {
			_, _ = fmt.Fprint(w, `{"budgets":[]}`)
			return
		}
		if r.URL.Query().Get("user") == "fixture-limited" {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"message":"Fixture rate limit exceeded"}`)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"message":"Fixture billing period rejected"}`)
	})
	ds := &Dataset{Days: []string{"2031-04-02"}, Users: []UserDay{{Login: "fixture-invalid"}, {Login: "fixture-limited"}}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, CollectUserBillings(ctx, ds, service, fixtureUserBillingSource(t, nil), nil))
	require.Len(t, ds.UserBillings, 2)
	assert.Equal(t, "bad_request", ds.UserBillings[0].Status)
	assert.Equal(t, "rate_limited", ds.UserBillings[1].Status)
	for _, row := range ds.UserBillings {
		assert.Nil(t, row.Amount)
		assert.Nil(t, row.SpendingLimit)
	}
}
