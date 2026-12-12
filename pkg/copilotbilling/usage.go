package copilotbilling

import (
	"fmt"
	"sort"
	"strings"

	"github.com/google/go-github/v93/github"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
)

// UsageOptions selects the period and filters of an AI credit usage report. Zero values are omitted.
type UsageOptions struct {
	Year         int
	Month        int
	Day          int
	Model        string
	Product      string
	User         string
	Organization string
	CostCenter   string
}

// Validate checks the period and that each filter is supported by the target scope.
func (o UsageOptions) Validate(scope Scope) error {
	if o.Year < 0 {
		return fmt.Errorf("--year must be a positive year")
	}
	if o.Month < 0 || o.Month > 12 {
		return fmt.Errorf("--month must be between 1 and 12")
	}
	if o.Day < 0 || o.Day > 31 {
		return fmt.Errorf("--day must be between 1 and 31")
	}
	if scope == ScopeUser && o.User != "" {
		return fmt.Errorf("--filter-user is not supported with --user")
	}
	if scope != ScopeEnterprise {
		if o.Organization != "" {
			return fmt.Errorf("--organization requires --enterprise")
		}
		if o.CostCenter != "" {
			return fmt.Errorf("--cost-center requires --enterprise")
		}
	} else if o.User != "" && o.Organization != "" {
		return fmt.Errorf("--filter-user and --organization cannot be used together")
	}
	return nil
}

func (o UsageOptions) apiOptions() *gh.AICreditUsageOptions {
	opts := &gh.AICreditUsageOptions{}
	if o.Year != 0 {
		opts.Year = &o.Year
	}
	if o.Month != 0 {
		opts.Month = &o.Month
	}
	if o.Day != 0 {
		opts.Day = &o.Day
	}
	if o.User != "" {
		opts.User = &o.User
	}
	if o.Model != "" {
		opts.Model = &o.Model
	}
	if o.Product != "" {
		opts.Product = &o.Product
	}
	return opts
}

func (o UsageOptions) enterpriseAPIOptions() *gh.EnterpriseAICreditUsageOptions {
	opts := &gh.EnterpriseAICreditUsageOptions{
		Organization: o.Organization,
		User:         o.User,
		Model:        o.Model,
		Product:      o.Product,
	}
	opts.Year = o.Year
	opts.Month = o.Month
	opts.Day = o.Day
	opts.CostCenterID = o.CostCenter
	return opts
}

// GroupBy is the key AI credit usage lines are summed by.
type GroupBy string

const (
	GroupByNone    GroupBy = "none"
	GroupByModel   GroupBy = "model"
	GroupByProduct GroupBy = "product"
	GroupBySKU     GroupBy = "sku"
)

// GroupByValues lists the accepted --group-by values.
func GroupByValues() []string {
	return []string{string(GroupByNone), string(GroupByModel), string(GroupByProduct), string(GroupBySKU)}
}

// ParseGroupBy validates a --group-by value; an empty value means GroupByNone.
func ParseGroupBy(value string) (GroupBy, error) {
	if value == "" {
		return GroupByNone, nil
	}
	for _, v := range GroupByValues() {
		if strings.EqualFold(value, v) {
			return GroupBy(v), nil
		}
	}
	return "", fmt.Errorf("invalid --group-by %q: must be one of %s", value, strings.Join(GroupByValues(), ", "))
}

// MixedUnit is the unit of a group whose lines are measured in different units.
const MixedUnit = "mixed"

// UsageGroup is the sum of the AI credit usage lines that share a group key. Amounts are in USD.
type UsageGroup struct {
	Key   string `json:"key"`
	Lines int    `json:"lines"`
	// Quantities are nil when the lines are measured in different units, as they cannot be summed.
	GrossQuantity    *float64 `json:"grossQuantity,omitempty"`
	DiscountQuantity *float64 `json:"discountQuantity,omitempty"`
	NetQuantity      *float64 `json:"netQuantity,omitempty"`
	UnitType         string   `json:"unitType"`
	GrossAmount      float64  `json:"grossAmount"`
	DiscountAmount   float64  `json:"discountAmount"`
	NetAmount        float64  `json:"netAmount"`
}

// UsageTotal is the sum of the amounts of every AI credit usage line, in USD.
type UsageTotal struct {
	GrossAmount    float64 `json:"grossAmount"`
	DiscountAmount float64 `json:"discountAmount"`
	NetAmount      float64 `json:"netAmount"`
}

// UsageSummary is an AI credit usage report aggregated by a group key.
type UsageSummary struct {
	TimePeriod   github.PremiumRequestUsageTimePeriod `json:"timePeriod"`
	Enterprise   *string                              `json:"enterprise,omitempty"`
	Organization *string                              `json:"organization,omitempty"`
	User         *string                              `json:"user,omitempty"`
	GroupBy      GroupBy                              `json:"groupBy"`
	Groups       []UsageGroup                         `json:"groups"`
	Total        UsageTotal                           `json:"total"`
}

// TotalUsage sums the amounts of every usage line in the report.
func TotalUsage(report *gh.AICreditUsageReport) UsageTotal {
	var total UsageTotal
	if report == nil {
		return total
	}
	for _, item := range report.UsageItems {
		if item == nil {
			continue
		}
		total.GrossAmount += item.GrossAmount
		total.DiscountAmount += item.DiscountAmount
		total.NetAmount += item.NetAmount
	}
	return total
}

func (by GroupBy) key(item *gh.AICreditUsageItem) string {
	switch by {
	case GroupByModel:
		return item.Model
	case GroupByProduct:
		return item.Product
	default:
		return item.SKU
	}
}

// SummarizeUsage sums the usage lines of the report by the group key, ordered by net amount (largest first) and key.
func SummarizeUsage(report *gh.AICreditUsageReport, by GroupBy) *UsageSummary {
	summary := &UsageSummary{GroupBy: by, Groups: []UsageGroup{}, Total: TotalUsage(report)}
	if report == nil {
		return summary
	}
	summary.TimePeriod = report.TimePeriod
	summary.Enterprise = report.Enterprise
	summary.Organization = report.Organization
	summary.User = report.User
	index := map[string]*UsageGroup{}
	var order []string
	for _, item := range report.UsageItems {
		if item == nil {
			continue
		}
		key := by.key(item)
		group, ok := index[key]
		if !ok {
			group = &UsageGroup{Key: key, UnitType: item.UnitType, GrossQuantity: new(float64), DiscountQuantity: new(float64), NetQuantity: new(float64)}
			index[key] = group
			order = append(order, key)
		} else if group.UnitType != item.UnitType {
			group.UnitType = MixedUnit
			group.GrossQuantity, group.DiscountQuantity, group.NetQuantity = nil, nil, nil
		}
		group.Lines++
		if group.NetQuantity != nil {
			*group.GrossQuantity += item.GrossQuantity
			*group.DiscountQuantity += item.DiscountQuantity
			*group.NetQuantity += item.NetQuantity
		}
		group.GrossAmount += item.GrossAmount
		group.DiscountAmount += item.DiscountAmount
		group.NetAmount += item.NetAmount
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := index[order[i]], index[order[j]]
		if a.NetAmount != b.NetAmount {
			return a.NetAmount > b.NetAmount
		}
		return a.Key < b.Key
	})
	for _, key := range order {
		summary.Groups = append(summary.Groups, *index[key])
	}
	return summary
}
