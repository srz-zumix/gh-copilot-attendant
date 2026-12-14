package render

import (
	"fmt"
	"html/template"
	"math"
	"strings"

	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotmetrics"
)

type copilotMetricsTeamBillingBar struct {
	label   string
	color   string
	amount  *float64
	partial bool
}

func copilotMetricsTeamBillingBars(row copilotmetrics.TeamBillingRow, endMonth bool) [2]copilotMetricsTeamBillingBar {
	gross, net := row.Billing.GrossBillingAmount, row.Billing.BillingAmount
	grossUsers, netUsers := row.GrossUsers, row.NetUsers
	if endMonth {
		gross, net = row.Billing.EndMonthGrossBillingAmount, row.Billing.EndMonthBillingAmount
		grossUsers, netUsers = row.EndGrossUsers, row.EndNetUsers
	}
	colors := copilotMetricsThemeRamps[copilotMetricsThemePurple]
	return [2]copilotMetricsTeamBillingBar{
		{label: "Gross", color: colors[0].hex(), amount: gross, partial: grossUsers < row.Members},
		{label: "Net", color: colors[1].hex(), amount: net, partial: netUsers < row.Members},
	}
}

func copilotMetricsTeamBillingPanels(s *copilotmetrics.Summary) []copilotMetricsHTMLPanel {
	if len(s.TeamBillings) == 0 {
		return nil
	}
	months := []string{copilotMetricsBillingPeriodText(s.BillingPeriodStart, s.BillingPeriodEnd, s.BillingPeriodToDate)}
	if end := s.BillingEndMonth; end != nil {
		months = append(months, copilotMetricsBillingPeriodText(end.Start, end.End, end.ToDate))
	}
	var low, high float64
	for i := range months {
		for _, row := range s.TeamBillings {
			for _, bar := range copilotMetricsTeamBillingBars(row, i > 0) {
				if bar.amount != nil {
					low, high = min(low, *bar.amount), max(high, *bar.amount)
				}
			}
		}
	}
	if low == high {
		high = 1
	}
	var panels []copilotMetricsHTMLPanel
	for i, month := range months {
		title := "AI credit charges by team: " + month
		panels = append(panels, copilotMetricsHTMLPanel{
			Title: title, Chart: copilotMetricsSVGTeamBilling(title, s.TeamBillings, i > 0, low, high),
		})
	}
	return panels
}

func copilotMetricsSVGTeamBilling(title string, rows []copilotmetrics.TeamBillingRow, endMonth bool, low, high float64) template.HTML {
	const (
		rowHeight = 34.0
		barHeight = 10.0
		plotWidth = copilotMetricsRepositoryChartWidth - copilotMetricsRepositoryChartLeft - copilotMetricsRepositoryChartRight
	)
	var b strings.Builder
	var legend []copilotMetricsRepositoryLegendItem
	for _, bar := range copilotMetricsTeamBillingBars(rows[0], endMonth) {
		legend = append(legend, copilotMetricsRepositoryLegendItem{Label: bar.label, Color: bar.color})
	}
	copilotMetricsWriteRepositoryLegend(&b, title, legend)
	b.WriteString(`<p class="chart-color-key">Amounts in USD. Faded bars and * mark partial subtotals. Users in multiple teams count in each; teams overlap.</p>`)
	scale := copilotMetricsOpenHorizontalChart(&b, title, len(rows), rowHeight, low, high, func(value float64) string {
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", value), "0"), ".")
	})
	zero := copilotMetricsRepositoryChartLeft - low*scale
	fmt.Fprintf(&b, `<line class="billing-zero-line" x1="%.2f" x2="%.2f" y1="%.1f" y2="%.1f" aria-hidden="true"/>`,
		zero, zero, copilotMetricsRepositoryChartTop-3, copilotMetricsRepositoryChartTop+float64(len(rows))*rowHeight)
	for i, row := range rows {
		y := copilotMetricsRepositoryChartTop + float64(i)*rowHeight
		bars := copilotMetricsTeamBillingBars(row, endMonth)
		tooltip := copilotMetricsTooltip{Heading: row.Slug}
		for _, bar := range bars {
			value := copilotMetricsBillingAmount(bar.amount, false).value
			if bar.amount != nil && bar.partial {
				value += " (partial)"
			}
			tooltip.Rows = append(tooltip.Rows, copilotMetricsTooltipRow{Label: bar.label, Value: value})
		}
		copilotMetricsWriteRepositoryLabel(&b, row.Slug, y-2, rowHeight)
		fmt.Fprintf(&b, `<g class="repository-bar" %s tabindex="0" role="img" aria-label="%s">`,
			tooltip.svgAttributes(copilotMetricsRepositoryChartLeft, y, plotWidth, rowHeight), template.HTMLEscapeString(tooltip.text()))
		fmt.Fprintf(&b, `<rect class="repository-chart-hit" x="%.1f" y="%.1f" width="%.1f" height="%.1f" aria-hidden="true"/>`,
			copilotMetricsRepositoryChartLeft, y, plotWidth, rowHeight)
		for j, bar := range bars {
			barY := y + 2 + float64(j)*14
			if bar.amount == nil || *bar.amount == 0 {
				value := copilotMetricsNA
				if bar.amount != nil {
					value = "$0.00"
					if bar.partial {
						value += "*"
					}
				}
				fmt.Fprintf(&b, `<text class="axis" x="%.1f" y="%.1f" aria-hidden="true">%s</text>`,
					copilotMetricsRepositoryChartLeft+4, barY+barHeight, value)
				continue
			}
			width := *bar.amount * scale
			opacity := 1.0
			if bar.partial {
				opacity = .5
			}
			fmt.Fprintf(&b, `<rect x="%.2f" y="%.1f" width="%.2f" height="%.1f" fill="%s" opacity="%.1f" aria-hidden="true"/>`,
				min(zero, zero+width), barY, math.Abs(width), barHeight, bar.color, opacity)
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg>`)
	// #nosec G203 -- labels are escaped; coordinates and colors are generated internally.
	return template.HTML(b.String())
}
