package billing

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotsettingscmd"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/render"
	"github.com/srz-zumix/go-gh-extension/pkg/cmdflags"
	sharedrender "github.com/srz-zumix/go-gh-extension/pkg/render"
)

// NewBudgetCmd creates the "budget" command.
func NewBudgetCmd(service *copilotbilling.Service) *cobra.Command {
	var target copilotbilling.TargetInput
	var opts copilotbilling.BudgetOptions
	var output sharedrender.RendererOptions

	cmd := &cobra.Command{
		Use:   "budget",
		Short: "List billing budgets of an organization or enterprise",
		Long: `List the billing budgets configured for an organization (--org) or an enterprise
(--enterprise), fetching every page. Without a target flag, the owner of the current
repository is used as the organization. Budgets are spending limits in USD (1 AI credit =
$0.01); they are not the included AI credit allowance. Each budget shows its amount,
consumed and remaining amounts when reported, whether further usage is stopped, and
whether alerts are sent.

Use --scope and --filter-user to filter budgets on the server, and --sku to keep only
budgets of a product SKU (for example ai_credits). When --filter-user is set and the API
reports it, the user's effective budget is shown as well.
Use --format json with --jq or --template to format the result.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := copilotsettingscmd.ValidateOutputFlags(cmd); err != nil {
				return fmt.Errorf("validate budget output: %w", err)
			}
			resolved, err := copilotbilling.ResolveTarget(target, false)
			if err != nil {
				return fmt.Errorf("resolve budget target: %w", err)
			}
			budgets, err := service.Budgets(cmd.Context(), resolved, opts)
			if err != nil {
				return fmt.Errorf("view billing budgets: %w", err)
			}
			r := render.NewOutputRenderer(output, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if err := render.RenderBillingBudgets(r, budgets); err != nil {
				return fmt.Errorf("render billing budgets: %w", err)
			}
			return nil
		},
	}

	f := cmd.Flags()
	f.StringVar(&target.Enterprise, "enterprise", "", "enterprise whose budgets to list, as [HOST/]ENTERPRISE")
	f.StringVar(&opts.User, "filter-user", "", "only include budgets that apply to this user")
	f.StringVar(&target.Organization, "org", "", "organization whose budgets to list, as [HOST/]ORG")
	f.StringVar(&opts.Scope, "scope", "", "only include budgets of this scope (for example enterprise, organization, repository, cost_center, or user)")
	f.StringVar(&opts.SKU, "sku", "", "only include budgets of this product SKU (for example ai_credits)")
	cmd.MarkFlagsMutuallyExclusive("org", "enterprise")
	cmdflags.AddFormatFlags(cmd, &output, "", []string{sharedrender.FormatMarkdown})
	return cmd
}
