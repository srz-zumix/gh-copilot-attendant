package render

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/cli/cli/v2/pkg/cmdutil"
	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
	sharedrender "github.com/srz-zumix/go-gh-extension/pkg/render"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fixtureAICreditReport() *gh.AICreditUsageReport {
	month := 2
	tokens := int64(77)
	return &gh.AICreditUsageReport{
		TimePeriod:   github.PremiumRequestUsageTimePeriod{Year: 2031, Month: &month},
		Organization: new("fixture-org"),
		UsageItems: []*gh.AICreditUsageItem{
			{PremiumRequestUsageItem: github.PremiumRequestUsageItem{Product: "copilot", SKU: "ai_credits", Model: "model-a", UnitType: "credits", PricePerUnit: 0.01, GrossQuantity: 300, GrossAmount: 3, DiscountQuantity: 100, DiscountAmount: 1, NetQuantity: 200, NetAmount: 2}, TokenInput: &tokens},
			nil,
			{PremiumRequestUsageItem: github.PremiumRequestUsageItem{Product: "copilot", SKU: "ai_credits", Model: "model-b", UnitType: "credits", GrossQuantity: 50, GrossAmount: 0.5, NetQuantity: 50, NetAmount: 0.5}},
		},
	}
}

func TestRenderAICreditUsageTable(t *testing.T) {
	output := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderAICreditUsage(&output.Renderer, fixtureAICreditReport()))
	out := output.Stdout.String()
	for _, want := range []string{"AI credit usage for 2031-02 (organization fixture-org)", "300", "Total (USD): gross 3.50, discount 1.00, net 2.50"} {
		assert.Contains(t, out, want)
	}
	assert.Regexp(t, `GROSS +%`, out)
	assert.Regexp(t, `model-a[^\n]*85\.7%`, out)
	assert.Regexp(t, `model-b[^\n]*14\.3%`, out)

	empty := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderAICreditUsage(&empty.Renderer, &gh.AICreditUsageReport{TimePeriod: github.PremiumRequestUsageTimePeriod{Year: 2031}}))
	assert.Contains(t, empty.Stdout.String(), "No AI credit usage.")
	assert.NotContains(t, empty.Stdout.String(), "Total")

	require.Error(t, RenderAICreditUsage(&sharedrender.NewStringRenderer(nil).Renderer, nil))
}

func TestRenderAICreditUsageShareWithoutPositiveGrossTotal(t *testing.T) {
	report := &gh.AICreditUsageReport{
		UsageItems: []*gh.AICreditUsageItem{{PremiumRequestUsageItem: github.PremiumRequestUsageItem{Model: "fixture-model"}}},
	}
	output := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderAICreditUsage(&output.Renderer, report))
	assert.Regexp(t, `fixture-model[^\n]*n/a`, output.Stdout.String())
}

func TestRenderAICreditUsageMarkdown(t *testing.T) {
	report := fixtureAICreditReport()
	for _, tt := range []struct {
		name   string
		header string
		render func(*sharedrender.Renderer) error
	}{
		{"ungrouped", "PRODUCT", func(r *sharedrender.Renderer) error {
			return RenderAICreditUsage(r, report)
		}},
		{"grouped", "MODEL", func(r *sharedrender.Renderer) error {
			return RenderAICreditUsageSummary(r, copilotbilling.SummarizeUsage(report, copilotbilling.GroupByModel))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			r := NewOutputRenderer(sharedrender.RendererOptions{Format: sharedrender.FormatMarkdown}, &out, io.Discard)
			require.NoError(t, tt.render(r))
			assert.Regexp(t, `(?m)^\| +`+tt.header+` +\|[^\n]+\n\|[-:| ]+\|$`, out.String())
			assert.Regexp(t, `(?m)^\|[^\n]*model-a[^\n]*85\.7%[^\n]*\|$`, out.String())
			assert.Contains(t, out.String(), "\n\nTotal (USD): gross 3.50")
		})
	}
}

func TestRenderAICreditUsageJSONKeepsTokens(t *testing.T) {
	output := sharedrender.NewStringRenderer(cmdutil.NewJSONExporter())
	require.NoError(t, RenderAICreditUsage(&output.Renderer, fixtureAICreditReport()))
	var body struct {
		UsageItems []map[string]any `json:"usageItems"`
	}
	require.NoError(t, json.Unmarshal(output.Stdout.Bytes(), &body))
	require.NotEmpty(t, body.UsageItems)
	assert.EqualValues(t, 77, body.UsageItems[0]["tokenInput"])
}

func TestRenderAICreditUsageSummary(t *testing.T) {
	report := fixtureAICreditReport()
	report.UsageItems = append(report.UsageItems, &gh.AICreditUsageItem{
		PremiumRequestUsageItem: github.PremiumRequestUsageItem{
			Product: "copilot", SKU: "ai_credits", Model: "model-b", UnitType: "credits",
			GrossQuantity: 400, GrossAmount: 4, DiscountQuantity: 400, DiscountAmount: 4,
		},
	})
	summary := copilotbilling.SummarizeUsage(report, copilotbilling.GroupByModel)
	output := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderAICreditUsageSummary(&output.Renderer, summary))
	out := output.Stdout.String()
	assert.Regexp(t, `GROSS +%`, out)
	assert.Less(t, strings.Index(out, "model-a"), strings.Index(out, "model-b"), "groups are ordered by net amount")
	assert.Regexp(t, `model-a[^\n]*40\.0%`, out)
	assert.Regexp(t, `model-b[^\n]*60\.0%`, out)
	assert.Contains(t, out, "Total (USD): gross 7.50, discount 5.00, net 2.50")

	exported := sharedrender.NewStringRenderer(cmdutil.NewJSONExporter())
	require.NoError(t, RenderAICreditUsageSummary(&exported.Renderer, summary))
	var body map[string]any
	require.NoError(t, json.Unmarshal(exported.Stdout.Bytes(), &body))
	assert.Equal(t, "model", body["groupBy"])
	assert.Len(t, body["groups"], 2)
}

func TestRenderBillingBudgets(t *testing.T) {
	amount := 20
	consumed := 7.25
	budgets := &gh.BillingBudgets{
		User:            new("fixture-user"),
		EffectiveBudget: &gh.BillingEffectiveBudget{ID: "eb-1", BudgetAmount: 5, ConsumedAmount: 1.5},
		Budgets: []*gh.BillingBudget{
			{
				EnterpriseBudget: github.EnterpriseBudget{
					ID: new("budget-1"), BudgetType: new("SkuPricing"), BudgetProductSKU: new("ai_credits"),
					BudgetScope: new("organization"), BudgetEntityName: new("fixture-org"), BudgetAmount: &amount,
					PreventFurtherUsage: new(true), BudgetAlerting: &github.EnterpriseBudgetAlerting{WillAlert: new(false)},
				},
				ConsumedAmount: &consumed,
				ExpiresAt:      new("2031-03-01"),
			},
			nil,
		},
	}
	output := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderBillingBudgets(&output.Renderer, budgets))
	out := output.Stdout.String()
	for _, want := range []string{
		"Effective budget for fixture-user (USD): budget 5, consumed 1.50, remaining 3.50 (budget eb-1)",
		"budget-1", "ai_credits", "fixture-org", "20", "7.25", "12.75", "true", "false", "2031-03-01",
	} {
		assert.Contains(t, out, want)
	}

	empty := sharedrender.NewStringRenderer(nil)
	require.NoError(t, RenderBillingBudgets(&empty.Renderer, &gh.BillingBudgets{}))
	assert.Contains(t, empty.Stdout.String(), "No budgets.")

	exported := sharedrender.NewStringRenderer(cmdutil.NewJSONExporter())
	require.NoError(t, RenderBillingBudgets(&exported.Renderer, budgets))
	var body map[string]any
	require.NoError(t, json.Unmarshal(exported.Stdout.Bytes(), &body))
	assert.Contains(t, body, "effective_budget")

	require.Error(t, RenderBillingBudgets(&sharedrender.NewStringRenderer(nil).Renderer, nil))
}
