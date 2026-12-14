package render

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotmetrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopilotMetricsTeamBillingChartScale(t *testing.T) {
	s := &copilotmetrics.Summary{
		BillingPeriodStart: "2031-04-01", BillingPeriodEnd: "2031-04-30",
		BillingEndMonth: &copilotmetrics.BillingMonth{Start: "2031-05-01", End: "2031-05-10", ToDate: true},
		TeamBillings: []copilotmetrics.TeamBillingRow{
			{Slug: "fixture-z", Members: 1, GrossUsers: 1, NetUsers: 1, EndGrossUsers: 1, EndNetUsers: 1, Billing: copilotmetrics.UserBillingRow{
				GrossBillingAmount: new(0.25), BillingAmount: new(-0.25), EndMonthGrossBillingAmount: new(0.75), EndMonthBillingAmount: new(0.25),
			}},
			{Slug: "fixture-a<&", Members: 1},
		},
	}
	panels := copilotMetricsTeamBillingPanels(s)
	require.Len(t, panels, 2)
	bars := regexp.MustCompile(`<rect x="([\d.]+)" y="[\d.]+" width="([\d.]+)" height="[\d.]+" fill=`)
	first, second := string(panels[0].Chart), string(panels[1].Chart)
	a, b := bars.FindAllStringSubmatch(first, -1), bars.FindAllStringSubmatch(second, -1)
	require.Len(t, a, 2)
	require.Len(t, b, 2)
	assert.Equal(t, copilotMetricsThemeRamps[copilotMetricsThemePurple][0].hex(), copilotMetricsTeamBillingBars(s.TeamBillings[0], false)[0].color)
	assert.Equal(t, copilotMetricsThemeRamps[copilotMetricsThemePurple][1].hex(), copilotMetricsTeamBillingBars(s.TeamBillings[0], false)[1].color)
	assert.Equal(t, a[0][2], a[1][2], "equal signed magnitudes have equal widths")
	assert.Equal(t, a[0][2], b[1][2], "equal amounts use equal widths across months")
	x, err := strconv.ParseFloat(a[1][1], 64)
	require.NoError(t, err)
	w, err := strconv.ParseFloat(a[1][2], 64)
	require.NoError(t, err)
	assert.Equal(t, a[0][1], fmt.Sprintf("%.2f", x+w), "negative bar ends where the positive bar starts")
	assert.Contains(t, first, "Net: $-0.25")
	assert.Contains(t, first, "fixture-z")
	assert.Greater(t, strings.Index(first, "fixture-a&lt;&amp;"), strings.Index(first, "fixture-z"), "chart follows table order")
	assert.Contains(t, second, "Gross: n/a")
	assert.Contains(t, second, "month to date")
}
