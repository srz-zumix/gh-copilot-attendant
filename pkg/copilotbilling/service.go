package copilotbilling

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
)

// ClientFactory constructs a GitHub client for a resolved target.
type ClientFactory func(repository.Repository) (*gh.GitHubClient, error)

// Service reads billing data through the shared GitHub wrappers.
type Service struct {
	newClient ClientFactory
}

// NewService creates a billing service with the supplied client factory.
func NewService(factory ClientFactory) *Service {
	return &Service{newClient: factory}
}

func (s *Service) client(target Target) (*gh.GitHubClient, error) {
	if s == nil || s.newClient == nil {
		return nil, fmt.Errorf("GitHub client factory is not configured")
	}
	client, err := s.newClient(target.Repository)
	if err != nil {
		return nil, fmt.Errorf("create GitHub client for %s: %w", target, err)
	}
	if client == nil {
		return nil, fmt.Errorf("create GitHub client for %s: factory returned nil", target)
	}
	return client, nil
}

// AICreditUsage gets the AI credit usage of the target after validating the options for its scope.
// An organization target with FallbackToUser is retried as a user when the organization endpoint returns 404.
func (s *Service) AICreditUsage(ctx context.Context, target Target, opts UsageOptions) (*gh.AICreditUsageReport, error) {
	report, err := s.aiCreditUsage(ctx, target, opts)
	if err == nil || !target.FallbackToUser || target.Scope != ScopeOrganization || !gh.IsHTTPNotFound(err) {
		return report, err
	}
	userTarget := target
	userTarget.Scope = ScopeUser
	userTarget.FallbackToUser = false
	if verr := opts.Validate(ScopeUser); verr != nil {
		return nil, fmt.Errorf("%w; retrying as %s is not possible: %w", err, userTarget, verr)
	}
	report, uerr := s.aiCreditUsage(ctx, userTarget, opts)
	if uerr != nil {
		return nil, fmt.Errorf("%w; retrying as %s also failed: %w", err, userTarget, uerr)
	}
	return report, nil
}

func (s *Service) aiCreditUsage(ctx context.Context, target Target, opts UsageOptions) (*gh.AICreditUsageReport, error) {
	if err := opts.Validate(target.Scope); err != nil {
		return nil, err
	}
	client, err := s.client(target)
	if err != nil {
		return nil, err
	}
	var report *gh.AICreditUsageReport
	switch target.Scope {
	case ScopeOrganization:
		report, err = gh.GetOrgAICreditUsage(ctx, client, target.Repository, opts.apiOptions())
	case ScopeUser:
		report, err = gh.GetUserAICreditUsage(ctx, client, target.Repository, opts.apiOptions())
	case ScopeEnterprise:
		report, err = gh.GetEnterpriseAICreditUsage(ctx, client, target.Repository, opts.enterpriseAPIOptions())
	default:
		return nil, fmt.Errorf("unsupported billing scope %q", target.Scope)
	}
	if err != nil {
		if target.Scope == ScopeUser && gh.IsHTTPNotFound(err) {
			return nil, fmt.Errorf("get AI credit usage of %s (the token needs the user scope; run `gh auth refresh -s user`): %w", target, err)
		}
		return nil, fmt.Errorf("get AI credit usage of %s: %w", target, err)
	}
	return report, nil
}

// BudgetOptions filters configured budgets. Scope and User are sent to the API; SKU is matched locally.
type BudgetOptions struct {
	Scope string
	User  string
	SKU   string
}

// Budgets gets every page of configured budgets of an organization or enterprise target.
func (s *Service) Budgets(ctx context.Context, target Target, opts BudgetOptions) (*gh.BillingBudgets, error) {
	if target.Scope != ScopeOrganization && target.Scope != ScopeEnterprise {
		return nil, fmt.Errorf("budgets are available for organizations and enterprises only")
	}
	client, err := s.client(target)
	if err != nil {
		return nil, err
	}
	apiOpts := &gh.BillingBudgetOptions{Scope: opts.Scope, User: opts.User}
	var budgets *gh.BillingBudgets
	if target.Scope == ScopeEnterprise {
		budgets, err = gh.ListAllEnterpriseBillingBudgets(ctx, client, target.Repository, apiOpts)
	} else {
		budgets, err = gh.ListAllOrgBillingBudgets(ctx, client, target.Repository, apiOpts)
	}
	if err != nil {
		return nil, fmt.Errorf("list budgets of %s: %w", target, err)
	}
	return FilterBudgetsBySKU(budgets, opts.SKU), nil
}

// EffectiveUserBudget is the current per-user limit reported by the Enterprise API.
type EffectiveUserBudget struct {
	AmountUSD          int
	SKU                string
	EnforcementEnabled bool
}

// EnterpriseEffectiveBudget reads the user's effective limit from the first budget page.
func (s *Service) EnterpriseEffectiveBudget(ctx context.Context, target Target, login string) (*EffectiveUserBudget, error) {
	if target.Scope != ScopeEnterprise {
		return nil, fmt.Errorf("effective user budgets require an enterprise target")
	}
	client, err := s.client(target)
	if err != nil {
		return nil, err
	}
	apiOpts := &gh.BillingBudgetOptions{User: login}
	apiOpts.Page = 1
	page, err := gh.ListEnterpriseBillingBudgets(ctx, client, target.Repository, apiOpts)
	if err != nil {
		return nil, fmt.Errorf("get effective user budget of %s: %w", target, err)
	}
	if page == nil {
		return nil, fmt.Errorf("effective budget response from %s was null", target)
	}
	if page.User != nil && !strings.EqualFold(*page.User, login) {
		return nil, fmt.Errorf("effective budget response from %s did not match the requested user", target)
	}
	summary := page.EffectiveBudget
	if summary == nil {
		if page.Budgets == nil {
			return nil, fmt.Errorf("effective budget response from %s did not contain budgets", target)
		}
		return nil, nil
	}
	if summary.ID == "" || summary.BudgetAmount < 0 {
		return nil, fmt.Errorf("effective budget response from %s did not contain a valid budget", target)
	}
	result := &EffectiveUserBudget{AmountUSD: summary.BudgetAmount}
	for _, budget := range page.Budgets {
		if budget != nil && budget.GetID() == summary.ID {
			result.SKU = budget.GetBudgetProductSKU()
			result.EnforcementEnabled = budget.GetPreventFurtherUsage()
			break
		}
	}
	return result, nil
}

// FilterBudgetsBySKU keeps the budgets whose product SKU matches sku case-insensitively and sets TotalCount
// to the number kept. An empty sku keeps every budget.
func FilterBudgetsBySKU(budgets *gh.BillingBudgets, sku string) *gh.BillingBudgets {
	if budgets == nil {
		return &gh.BillingBudgets{Budgets: []*gh.BillingBudget{}}
	}
	if budgets.Budgets == nil {
		budgets.Budgets = []*gh.BillingBudget{}
	}
	if sku == "" {
		return budgets
	}
	filtered := *budgets
	filtered.Budgets = []*gh.BillingBudget{}
	for _, b := range budgets.Budgets {
		if b != nil && strings.EqualFold(b.GetBudgetProductSKU(), sku) {
			filtered.Budgets = append(filtered.Budgets, b)
		}
	}
	if filtered.EffectiveBudget != nil && !slices.ContainsFunc(filtered.Budgets, func(b *gh.BillingBudget) bool {
		return b.GetID() == filtered.EffectiveBudget.ID
	}) {
		filtered.EffectiveBudget = nil
	}
	count := len(filtered.Budgets)
	filtered.TotalCount = &count
	return &filtered
}

// BudgetRemaining returns the budget amount minus the consumed amount, in USD.
// It returns nil when the API did not report either value. The result can be negative when usage exceeds the budget.
func BudgetRemaining(b *gh.BillingBudget) *float64 {
	if b == nil || b.BudgetAmount == nil || b.ConsumedAmount == nil {
		return nil
	}
	remaining := float64(*b.BudgetAmount) - *b.ConsumedAmount
	return &remaining
}
