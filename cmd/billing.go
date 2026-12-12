package cmd

import (
	"github.com/spf13/cobra"
	"github.com/srz-zumix/gh-copilot-attendant/cmd/billing"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotbilling"
	"github.com/srz-zumix/go-gh-extension/pkg/gh"
)

// NewBillingCmd creates the "billing" command and its subcommands.
func NewBillingCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "billing",
		Short: "View GitHub AI credit usage and billing budgets",
	}
	service := copilotbilling.NewService(gh.NewGitHubClientWithRepo)
	cmd.AddCommand(billing.NewAICreditCmd(service))
	cmd.AddCommand(billing.NewBudgetCmd(service))
	return cmd
}

func init() {
	rootCmd.AddCommand(NewBillingCmd())
}
