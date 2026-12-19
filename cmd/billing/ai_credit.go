package billing

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotsettingscmd"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/render"
	"github.com/srz-zumix/go-gh-extension/pkg/cmdflags"
	sharedrender "github.com/srz-zumix/go-gh-extension/pkg/render"
)

// NewAICreditCmd creates the "ai-credit" command.
func NewAICreditCmd(service *copilotbilling.Service) *cobra.Command {
	var target copilotbilling.TargetInput
	var opts copilotbilling.UsageOptions
	var groupBy string
	var output sharedrender.RendererOptions

	cmd := &cobra.Command{
		Use:   "ai-credit",
		Short: "View AI credit usage of an organization, enterprise, or user",
		Long: `View the AI credit usage billed to an organization (--org), an enterprise (--enterprise),
or a user's personal account (--user). Without a target flag, the owner of the current
repository is used as the organization, and is retried as a user when the organization
endpoint returns 404. The caller needs billing access to the account (for example an
organization owner or billing manager); user usage needs a token with the user scope
(gh auth refresh -s user).

Use --year, --month, and --day to select the period; the API defaults to the current
month. Use --model, --product, and --filter-user to narrow the usage. --organization and
--cost-center are available with --enterprise only. --filter-user cannot be combined with
--user or --organization.

--group-by sums the usage lines by model, product, or sku, ordered by net amount; the
default (none) lists every usage line. In table output, GROSS % is each row's share of
the total gross amount after filters. Amounts are in USD (1 AI credit = $0.01). The API
does not report the included AI credit allowance or its remaining amount.
Use --format json with --jq or --template to format the result; with --group-by none the
raw report, including token counts, is exported.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := copilotsettingscmd.ValidateOutputFlags(cmd); err != nil {
				return fmt.Errorf("validate AI credit usage output: %w", err)
			}
			by, err := copilotbilling.ParseGroupBy(groupBy)
			if err != nil {
				return fmt.Errorf("parse --group-by: %w", err)
			}
			resolved, err := copilotbilling.ResolveTarget(target, true)
			if err != nil {
				return fmt.Errorf("resolve AI credit usage target: %w", err)
			}
			report, err := service.AICreditUsage(cmd.Context(), resolved, opts)
			if err != nil {
				return fmt.Errorf("view AI credit usage: %w", err)
			}
			r := render.NewOutputRenderer(output, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if by == copilotbilling.GroupByNone {
				err = render.RenderAICreditUsage(r, report)
			} else {
				err = render.RenderAICreditUsageSummary(r, copilotbilling.SummarizeUsage(report, by))
			}
			if err != nil {
				return fmt.Errorf("render AI credit usage: %w", err)
			}
			return nil
		},
	}

	f := cmd.Flags()
	f.StringVar(&opts.CostCenter, "cost-center", "", "only include usage of this cost center ID; requires --enterprise")
	f.IntVar(&opts.Day, "day", 0, "day of the month (1-31) to report (default: the whole month)")
	f.StringVar(&target.Enterprise, "enterprise", "", "enterprise to report on, as [HOST/]ENTERPRISE")
	f.StringVar(&opts.User, "filter-user", "", "only include usage of this user; incompatible with --user and --organization")
	f.StringVar(&groupBy, "group-by", string(copilotbilling.GroupByNone), "sum usage by: "+strings.Join(copilotbilling.GroupByValues(), ", "))
	f.StringVar(&opts.Model, "model", "", "only include usage of this model")
	f.IntVar(&opts.Month, "month", 0, "month (1-12) to report (default: the current month)")
	f.StringVar(&target.Organization, "org", "", "organization to report on, as [HOST/]ORG")
	f.StringVar(&opts.Organization, "organization", "", "only include usage of this organization; requires --enterprise")
	f.StringVar(&opts.Product, "product", "", "only include usage of this product")
	f.StringVar(&target.User, "user", "", "user whose personal AI credit usage to report, as [HOST/]USER")
	f.IntVar(&opts.Year, "year", 0, "year to report (default: the current year)")
	cmd.MarkFlagsMutuallyExclusive("org", "enterprise", "user")
	_ = cmd.RegisterFlagCompletionFunc("group-by", cobra.FixedCompletions(copilotbilling.GroupByValues(), cobra.ShellCompDirectiveNoFileComp))
	cmdflags.AddFormatFlags(cmd, &output, "", []string{sharedrender.FormatMarkdown})
	return cmd
}
