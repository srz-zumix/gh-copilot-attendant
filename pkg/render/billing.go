package render

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
	sharedrender "github.com/srz-zumix/go-gh-extension/pkg/render"
)

func formatBillingNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatBillingAmount(v float64) string {
	return fmt.Sprintf("%.2f", v)
}

func formatBillingGrossShare(gross, total float64) string {
	if total <= 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", gross/total*100)
}

func formatOptionalNumber(v *float64) string {
	if v == nil {
		return ""
	}
	return formatBillingNumber(*v)
}

func formatOptionalAmount(v *float64) string {
	if v == nil {
		return ""
	}
	return formatBillingAmount(*v)
}

func formatTimePeriod(p github.PremiumRequestUsageTimePeriod) string {
	period := strconv.Itoa(p.Year)
	if p.Month != nil {
		period += fmt.Sprintf("-%02d", *p.Month)
		if p.Day != nil {
			period += fmt.Sprintf("-%02d", *p.Day)
		}
	}
	return period
}

// withTrackedOutput runs render and reports write errors the table renderer can discard.
func withTrackedOutput(r *sharedrender.Renderer, render func() error) error {
	original := r.IO.Out
	output := &errorTrackingWriter{outputStream: original}
	r.IO.Out = output
	defer func() { r.IO.Out = original }()
	err := render()
	return errors.Join(err, output.err)
}

func writeAICreditHeader(r *sharedrender.Renderer, period github.PremiumRequestUsageTimePeriod, enterprise, organization, user *string) {
	var account []string
	for _, a := range []struct {
		label string
		value *string
	}{{"enterprise", enterprise}, {"organization", organization}, {"user", user}} {
		if a.value != nil && *a.value != "" {
			account = append(account, a.label+" "+*a.value)
		}
	}
	line := "AI credit usage for " + formatTimePeriod(period)
	if len(account) > 0 {
		line += " (" + strings.Join(account, ", ") + ")"
	}
	r.WriteLine(line)
}

func writeAICreditTotal(r *sharedrender.Renderer, total copilotbilling.UsageTotal) {
	r.WriteLine(fmt.Sprintf("Total (USD): gross %s, discount %s, net %s",
		formatBillingAmount(total.GrossAmount), formatBillingAmount(total.DiscountAmount), formatBillingAmount(total.NetAmount)))
}

// RenderAICreditUsage prints every usage line of an AI credit usage report and its total.
func RenderAICreditUsage(r *sharedrender.Renderer, report *gh.AICreditUsageReport) error {
	if report == nil {
		return fmt.Errorf("expected a non-nil AI credit usage report")
	}
	if r.HasExporter() {
		return r.RenderExportedData(report)
	}
	return withTrackedOutput(r, func() error {
		writeAICreditHeader(r, report.TimePeriod, report.Enterprise, report.Organization, report.User)
		total := copilotbilling.TotalUsage(report)
		table := r.NewTableWriter([]string{"PRODUCT", "SKU", "MODEL", "UNIT", "PRICE", "GROSS QTY", "GROSS", "GROSS %", "DISCOUNT QTY", "DISCOUNT", "NET QTY", "NET"})
		lines := 0
		for _, item := range report.UsageItems {
			if item == nil {
				continue
			}
			lines++
			table.Append([]string{
				item.Product, item.SKU, item.Model, item.UnitType, formatBillingNumber(item.PricePerUnit),
				formatBillingNumber(item.GrossQuantity), formatBillingAmount(item.GrossAmount),
				formatBillingGrossShare(item.GrossAmount, total.GrossAmount),
				formatBillingNumber(item.DiscountQuantity), formatBillingAmount(item.DiscountAmount),
				formatBillingNumber(item.NetQuantity), formatBillingAmount(item.NetAmount),
			})
		}
		if lines == 0 {
			r.WriteLine("No AI credit usage.")
			return nil
		}
		if err := table.Render(); err != nil {
			return err
		}
		writeAICreditTotal(r, total)
		return nil
	})
}

// RenderAICreditUsageSummary prints AI credit usage summed by a group key and its total.
func RenderAICreditUsageSummary(r *sharedrender.Renderer, summary *copilotbilling.UsageSummary) error {
	if summary == nil {
		return fmt.Errorf("expected a non-nil AI credit usage summary")
	}
	if r.HasExporter() {
		return r.RenderExportedData(summary)
	}
	return withTrackedOutput(r, func() error {
		writeAICreditHeader(r, summary.TimePeriod, summary.Enterprise, summary.Organization, summary.User)
		if len(summary.Groups) == 0 {
			r.WriteLine("No AI credit usage.")
			return nil
		}
		table := r.NewTableWriter([]string{strings.ToUpper(string(summary.GroupBy)), "LINES", "UNIT", "GROSS QTY", "GROSS", "GROSS %", "DISCOUNT QTY", "DISCOUNT", "NET QTY", "NET"})
		for _, g := range summary.Groups {
			table.Append([]string{
				g.Key, strconv.Itoa(g.Lines), g.UnitType,
				formatOptionalNumber(g.GrossQuantity), formatBillingAmount(g.GrossAmount),
				formatBillingGrossShare(g.GrossAmount, summary.Total.GrossAmount),
				formatOptionalNumber(g.DiscountQuantity), formatBillingAmount(g.DiscountAmount),
				formatOptionalNumber(g.NetQuantity), formatBillingAmount(g.NetAmount),
			})
		}
		if err := table.Render(); err != nil {
			return err
		}
		writeAICreditTotal(r, summary.Total)
		return nil
	})
}

// RenderBillingBudgets prints configured budgets with their consumed and remaining amounts in USD.
func RenderBillingBudgets(r *sharedrender.Renderer, budgets *gh.BillingBudgets) error {
	if budgets == nil {
		return fmt.Errorf("expected non-nil billing budgets")
	}
	if r.HasExporter() {
		return r.RenderExportedData(budgets)
	}
	return withTrackedOutput(r, func() error {
		if budgets.EffectiveBudget != nil {
			user := ""
			if budgets.User != nil {
				user = " for " + *budgets.User
			}
			eb := budgets.EffectiveBudget
			r.WriteLine(fmt.Sprintf("Effective budget%s (USD): budget %d, consumed %s, remaining %s (budget %s)",
				user, eb.BudgetAmount, formatBillingAmount(eb.ConsumedAmount),
				formatBillingAmount(float64(eb.BudgetAmount)-eb.ConsumedAmount), eb.ID))
		}
		if len(budgets.Budgets) == 0 {
			r.WriteLine("No budgets.")
			return nil
		}
		table := r.NewTableWriter([]string{"ID", "TYPE", "SKU", "SCOPE", "ENTITY", "USER", "BUDGET", "CONSUMED", "REMAINING", "STOP USAGE", "ALERT", "EXPIRES"})
		for _, b := range budgets.Budgets {
			if b == nil {
				continue
			}
			budget := ""
			if b.BudgetAmount != nil {
				budget = strconv.Itoa(*b.BudgetAmount)
			}
			stop := ""
			if b.PreventFurtherUsage != nil {
				stop = strconv.FormatBool(*b.PreventFurtherUsage)
			}
			alert := ""
			if b.BudgetAlerting != nil && b.BudgetAlerting.WillAlert != nil {
				alert = strconv.FormatBool(*b.BudgetAlerting.WillAlert)
			}
			table.Append([]string{
				b.GetID(), b.GetBudgetType(), b.GetBudgetProductSKU(), b.GetBudgetScope(), b.GetBudgetEntityName(),
				sharedrender.ToString(b.User), budget, formatOptionalAmount(b.ConsumedAmount),
				formatOptionalAmount(copilotbilling.BudgetRemaining(b)), stop, alert, sharedrender.ToString(b.ExpiresAt),
			})
		}
		return table.Render()
	})
}
