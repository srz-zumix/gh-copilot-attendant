package copilotbilling

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
	"github.com/srz-zumix/go-gh-extension/pkg/gh/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveTarget(t *testing.T) {
	tests := []struct {
		name      string
		input     TargetInput
		allowUser bool
		scope     Scope
		host      string
		owner     string
		wantErr   string
	}{
		{name: "organization", input: TargetInput{Organization: "fixture-org"}, scope: ScopeOrganization, host: "github.com", owner: "fixture-org"},
		{name: "enterprise with host", input: TargetInput{Enterprise: "ghe.example.test/fixture-ent"}, scope: ScopeEnterprise, host: "ghe.example.test", owner: "fixture-ent"},
		{name: "user", input: TargetInput{User: "fixture-user"}, allowUser: true, scope: ScopeUser, host: "github.com", owner: "fixture-user"},
		{name: "user not allowed", input: TargetInput{User: "fixture-user"}, wantErr: "--user is not supported"},
		{name: "two targets", input: TargetInput{Organization: "a", Enterprise: "b"}, allowUser: true, wantErr: "specify only one of --org, --enterprise, or --user"},
		{name: "whitespace", input: TargetInput{Organization: "fixture org"}, wantErr: "must not be empty or contain whitespace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GH_HOST", "github.com")
			got, err := ResolveTarget(tt.input, tt.allowUser)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.scope, got.Scope)
			assert.Equal(t, tt.host, got.Repository.Host)
			assert.Equal(t, tt.owner, got.Repository.Owner)
			assert.Empty(t, got.Repository.Name)
		})
	}
}

func TestUsageOptionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		opts    UsageOptions
		scope   Scope
		wantErr string
	}{
		{name: "empty", scope: ScopeUser},
		{name: "enterprise organization filter", opts: UsageOptions{Year: 2031, Month: 12, Day: 31, Organization: "fixture-org", CostCenter: "fixture-center"}, scope: ScopeEnterprise},
		{name: "enterprise user filter", opts: UsageOptions{User: "fixture-user"}, scope: ScopeEnterprise},
		{name: "month", opts: UsageOptions{Month: 13}, scope: ScopeOrganization, wantErr: "--month"},
		{name: "day", opts: UsageOptions{Day: 32}, scope: ScopeOrganization, wantErr: "--day"},
		{name: "year", opts: UsageOptions{Year: -1}, scope: ScopeOrganization, wantErr: "--year"},
		{name: "filter user with user", opts: UsageOptions{User: "u"}, scope: ScopeUser, wantErr: "--filter-user"},
		{name: "organization filter", opts: UsageOptions{Organization: "o"}, scope: ScopeOrganization, wantErr: "--organization requires --enterprise"},
		{name: "cost center", opts: UsageOptions{CostCenter: "c"}, scope: ScopeUser, wantErr: "--cost-center requires --enterprise"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.opts.Validate(tt.scope)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestParseGroupBy(t *testing.T) {
	got, err := ParseGroupBy("")
	require.NoError(t, err)
	assert.Equal(t, GroupByNone, got)
	got, err = ParseGroupBy("Model")
	require.NoError(t, err)
	assert.Equal(t, GroupByModel, got)
	_, err = ParseGroupBy("user")
	require.Error(t, err)
}

func usageItem(product, sku, model, unit string, quantity, gross, discount float64) *gh.AICreditUsageItem {
	return &gh.AICreditUsageItem{PremiumRequestUsageItem: github.PremiumRequestUsageItem{
		Product: product, SKU: sku, Model: model, UnitType: unit,
		GrossQuantity: quantity, GrossAmount: gross, DiscountQuantity: quantity / 2, DiscountAmount: discount,
		NetQuantity: quantity / 2, NetAmount: gross - discount,
	}}
}

func TestSummarizeUsage(t *testing.T) {
	org := "fixture-org"
	report := &gh.AICreditUsageReport{
		TimePeriod:   github.PremiumRequestUsageTimePeriod{Year: 2031},
		Organization: &org,
		UsageItems: []*gh.AICreditUsageItem{
			usageItem("copilot", "ai_credits", "model-a", "credits", 100, 1, 0.5),
			nil,
			usageItem("copilot", "ai_credits", "model-b", "credits", 400, 4, 0),
			usageItem("copilot", "ai_credits", "model-a", "tokens", 10, 0.5, 0),
		},
	}

	byModel := SummarizeUsage(report, GroupByModel)
	require.Len(t, byModel.Groups, 2)
	assert.Equal(t, "model-b", byModel.Groups[0].Key, "largest net amount first")
	modelA := byModel.Groups[1]
	assert.Equal(t, 2, modelA.Lines)
	assert.Equal(t, MixedUnit, modelA.UnitType)
	assert.Nil(t, modelA.NetQuantity)
	assert.InDelta(t, 1.0, modelA.NetAmount, 1e-9)
	assert.InDelta(t, 5.5, byModel.Total.GrossAmount, 1e-9)
	assert.InDelta(t, 5.0, byModel.Total.NetAmount, 1e-9)
	assert.Equal(t, &org, byModel.Organization)

	bySKU := SummarizeUsage(&gh.AICreditUsageReport{UsageItems: report.UsageItems[:3]}, GroupBySKU)
	require.Len(t, bySKU.Groups, 1)
	require.NotNil(t, bySKU.Groups[0].NetQuantity)
	assert.InDelta(t, 250.0, *bySKU.Groups[0].NetQuantity, 1e-9)

	empty := SummarizeUsage(nil, GroupByProduct)
	assert.NotNil(t, empty.Groups)
	assert.Empty(t, empty.Groups)
}

func TestFilterBudgetsBySKUAndRemaining(t *testing.T) {
	amount := 10
	consumed := 12.5
	total := 3
	budgets := &gh.BillingBudgets{TotalCount: &total, Budgets: []*gh.BillingBudget{
		{EnterpriseBudget: github.EnterpriseBudget{ID: new("b1"), BudgetProductSKU: new("AI_Credits"), BudgetAmount: &amount}, ConsumedAmount: &consumed},
		{EnterpriseBudget: github.EnterpriseBudget{ID: new("b2"), BudgetProductSKU: new("actions_linux")}},
		nil,
	}}
	filtered := FilterBudgetsBySKU(budgets, "ai_credits")
	require.Len(t, filtered.Budgets, 1)
	assert.Equal(t, "b1", filtered.Budgets[0].GetID())
	require.NotNil(t, filtered.TotalCount)
	assert.Equal(t, 1, *filtered.TotalCount)
	assert.Len(t, budgets.Budgets, 3, "input must not be modified")
	assert.Len(t, FilterBudgetsBySKU(budgets, "").Budgets, 3)
	assert.NotNil(t, FilterBudgetsBySKU(nil, "x").Budgets)

	remaining := BudgetRemaining(budgets.Budgets[0])
	require.NotNil(t, remaining)
	assert.InDelta(t, -2.5, *remaining, 1e-9)
	assert.Nil(t, BudgetRemaining(budgets.Budgets[1]))
}

type pathRecorder struct {
	mu    sync.Mutex
	paths []string
	body  map[string]string
}

func newHTTPService(t *testing.T, body map[string]string) (*Service, *pathRecorder) {
	t.Helper()
	rec := &pathRecorder{body: body}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.paths = append(rec.paths, r.URL.RequestURI())
		rec.mu.Unlock()
		b, ok := rec.body[r.URL.RequestURI()]
		if !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(b))
	}))
	t.Cleanup(server.Close)
	base := server.URL + "/"
	api, err := github.NewClient(github.WithHTTPClient(server.Client()), github.WithURLs(&base, nil))
	require.NoError(t, err)
	shared, err := client.NewClient(api)
	require.NoError(t, err)
	return NewService(func(repository.Repository) (*gh.GitHubClient, error) { return shared, nil }), rec
}

func TestServiceAICreditUsageSelectsEndpoint(t *testing.T) {
	const usage = `{"timePeriod":{"year":2031},"usageItems":[{"product":"copilot","sku":"ai_credits","netAmount":1.25,"tokenInput":42}]}`
	tests := []struct {
		name   string
		target Target
		opts   UsageOptions
		uri    string
	}{
		{"organization", Target{Repository: repository.Repository{Owner: "fixture-org"}, Scope: ScopeOrganization}, UsageOptions{Year: 2031, Month: 2, User: "fixture-user"}, "/organizations/fixture-org/settings/billing/ai_credit/usage?month=2&user=fixture-user&year=2031"},
		{"user", Target{Repository: repository.Repository{Owner: "fixture-user"}, Scope: ScopeUser}, UsageOptions{Model: "model-a"}, "/users/fixture-user/settings/billing/ai_credit/usage?model=model-a"},
		{"enterprise", Target{Repository: repository.Repository{Owner: "fixture-ent"}, Scope: ScopeEnterprise}, UsageOptions{Day: 3, Organization: "fixture-org", CostCenter: "cc-1"}, "/enterprises/fixture-ent/settings/billing/ai_credit/usage?cost_center_id=cc-1&day=3&organization=fixture-org"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, rec := newHTTPService(t, map[string]string{tt.uri: usage})
			report, err := service.AICreditUsage(t.Context(), tt.target, tt.opts)
			require.NoError(t, err)
			assert.Equal(t, []string{tt.uri}, rec.paths)
			require.Len(t, report.UsageItems, 1)
			require.NotNil(t, report.UsageItems[0].TokenInput)
			assert.Equal(t, int64(42), *report.UsageItems[0].TokenInput)
		})
	}
}

func TestServiceAICreditUsageRejectsInvalidOptionsBeforeRequest(t *testing.T) {
	service, rec := newHTTPService(t, nil)
	_, err := service.AICreditUsage(t.Context(), Target{Repository: repository.Repository{Owner: "fixture-user"}, Scope: ScopeUser}, UsageOptions{User: "other"})
	require.Error(t, err)
	assert.Empty(t, rec.paths)

	_, err = service.AICreditUsage(t.Context(),
		Target{Repository: repository.Repository{Owner: "fixture-ent"}, Scope: ScopeEnterprise},
		UsageOptions{User: "fixture-user", Organization: "fixture-org"})
	require.ErrorContains(t, err, "--filter-user and --organization cannot be used together")
	assert.Empty(t, rec.paths)
}

func TestServiceBudgetsFetchesAllPagesAndFiltersSKU(t *testing.T) {
	base := "/organizations/fixture-org/settings/billing/budgets"
	service, rec := newHTTPService(t, map[string]string{
		base + "?page=1&scope=organization": `{"budgets":[{"id":"b1","budget_product_sku":"ai_credits"}],"has_next_page":true}`,
		base + "?page=2&scope=organization": `{"budgets":[{"id":"b2","budget_product_sku":"actions_linux"},{"id":"b3","budget_product_sku":"ai_credits"}],"has_next_page":false}`,
	})
	budgets, err := service.Budgets(t.Context(), Target{Repository: repository.Repository{Owner: "fixture-org"}, Scope: ScopeOrganization}, BudgetOptions{Scope: "organization", SKU: "ai_credits"})
	require.NoError(t, err)
	assert.Len(t, rec.paths, 2)
	require.Len(t, budgets.Budgets, 2)
	assert.Equal(t, "b1", budgets.Budgets[0].GetID())
	assert.Equal(t, "b3", budgets.Budgets[1].GetID())

	_, err = service.Budgets(t.Context(), Target{Scope: ScopeUser}, BudgetOptions{})
	require.Error(t, err)
}

func TestResolveTargetDefaultsToCurrentRepositoryOwner(t *testing.T) {
	t.Setenv("GH_REPO", "ghe.example.test/fixture-org/fixture-repo")
	got, err := ResolveTarget(TargetInput{}, true)
	require.NoError(t, err)
	assert.Equal(t, ScopeOrganization, got.Scope)
	assert.Equal(t, "ghe.example.test", got.Repository.Host)
	assert.Equal(t, "fixture-org", got.Repository.Owner)
	assert.Empty(t, got.Repository.Name)
	assert.True(t, got.FallbackToUser)

	got, err = ResolveTarget(TargetInput{}, false)
	require.NoError(t, err)
	assert.False(t, got.FallbackToUser)

	got, err = ResolveTarget(TargetInput{Organization: "fixture-org"}, true)
	require.NoError(t, err)
	assert.False(t, got.FallbackToUser)
}

func TestServiceAICreditUsageFallsBackToUser(t *testing.T) {
	const userURI = "/users/fixture-owner/settings/billing/ai_credit/usage"
	const orgURI = "/organizations/fixture-owner/settings/billing/ai_credit/usage"
	target := Target{Repository: repository.Repository{Owner: "fixture-owner"}, Scope: ScopeOrganization, FallbackToUser: true}

	t.Run("user found", func(t *testing.T) {
		service, rec := newHTTPService(t, map[string]string{userURI: `{"usageItems":[{"sku":"ai_credits","netAmount":2}]}`})
		report, err := service.AICreditUsage(t.Context(), target, UsageOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{orgURI, userURI}, rec.paths)
		require.Len(t, report.UsageItems, 1)
	})
	t.Run("user not found", func(t *testing.T) {
		service, rec := newHTTPService(t, nil)
		_, err := service.AICreditUsage(t.Context(), target, UsageOptions{})
		require.Error(t, err)
		assert.Equal(t, []string{orgURI, userURI}, rec.paths)
		assert.Contains(t, err.Error(), "gh auth refresh -s user")
	})
	t.Run("options invalid for user", func(t *testing.T) {
		service, rec := newHTTPService(t, nil)
		_, err := service.AICreditUsage(t.Context(), target, UsageOptions{User: "fixture-member"})
		require.Error(t, err)
		assert.Equal(t, []string{orgURI + "?user=fixture-member"}, rec.paths)
		assert.Contains(t, err.Error(), "--filter-user is not supported with --user")
	})
	t.Run("explicit organization", func(t *testing.T) {
		service, rec := newHTTPService(t, nil)
		_, err := service.AICreditUsage(t.Context(), Target{Repository: target.Repository, Scope: ScopeOrganization}, UsageOptions{})
		require.Error(t, err)
		assert.Equal(t, []string{orgURI}, rec.paths)
	})
}
