// Package copilotbilling reads AI credit usage and configured billing budgets.
package copilotbilling

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/srz-zumix/go-gh-extension/pkg/parser"
)

// Scope is the kind of account whose billing data is read.
type Scope string

const (
	ScopeOrganization Scope = "organization"
	ScopeEnterprise   Scope = "enterprise"
	ScopeUser         Scope = "user"
)

// TargetInput contains the raw values of the target flags.
type TargetInput struct {
	Organization string
	Enterprise   string
	User         string
}

// Target identifies an organization, enterprise or user on a GitHub host.
type Target struct {
	Repository repository.Repository
	Scope      Scope
	// FallbackToUser retries an organization target as a user when the organization endpoint returns 404.
	// It is set for the default target, whose owner may be a personal account.
	FallbackToUser bool
}

func (t Target) String() string {
	return fmt.Sprintf("%s %q", t.Scope, parser.GetRepositoryFullNameWithHost(t.Repository))
}

type targetFlag struct {
	flag  string
	value string
	scope Scope
}

// ResolveTarget resolves at most one of --org, --enterprise or --user. --user is accepted only when allowUser is true.
// Without a target flag, the owner of the current repository is used as the organization; when allowUser is true,
// the target falls back to the owner as a user if the organization endpoint is not found.
func ResolveTarget(input TargetInput, allowUser bool) (Target, error) {
	flags := "--org or --enterprise"
	if allowUser {
		flags = "--org, --enterprise, or --user"
	}
	var selected []targetFlag
	for _, s := range []targetFlag{
		{"--org", input.Organization, ScopeOrganization},
		{"--enterprise", input.Enterprise, ScopeEnterprise},
		{"--user", input.User, ScopeUser},
	} {
		if s.value != "" {
			selected = append(selected, s)
		}
	}
	if len(selected) > 1 {
		return Target{}, fmt.Errorf("specify only one of %s", flags)
	}
	if len(selected) == 0 {
		repo, err := parser.Repository()
		if err != nil {
			return Target{}, fmt.Errorf("resolve the current repository owner (specify %s): %w", flags, err)
		}
		if strings.TrimSpace(repo.Owner) == "" {
			return Target{}, fmt.Errorf("the current repository has no owner; specify %s", flags)
		}
		repo.Name = ""
		return Target{Repository: repo, Scope: ScopeOrganization, FallbackToUser: allowUser}, nil
	}
	s := selected[0]
	if s.scope == ScopeUser && !allowUser {
		return Target{}, fmt.Errorf("--user is not supported; specify %s", flags)
	}
	if strings.TrimSpace(s.value) == "" || strings.ContainsFunc(s.value, unicode.IsSpace) {
		return Target{}, fmt.Errorf("%s must not be empty or contain whitespace", s.flag)
	}
	repo, err := parser.Repository(parser.RepositoryOwnerWithHost(s.value))
	if err != nil {
		return Target{}, fmt.Errorf("resolve %s %q: %w", s.flag, s.value, err)
	}
	if strings.TrimSpace(repo.Owner) == "" {
		return Target{}, fmt.Errorf("%s must include an account name", s.flag)
	}
	repo.Name = ""
	return Target{Repository: repo, Scope: s.scope}, nil
}
