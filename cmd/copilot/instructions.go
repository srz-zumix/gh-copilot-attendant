package copilot

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/srz-zumix/gh-copilot-attendant/pkg/copilotinstructions"
)

// NewInstructionsCmd creates the "instructions" command.
func NewInstructionsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "instructions",
		Short: "Manage user-level Copilot CLI instructions",
	}
	cmd.AddCommand(NewSplitGitReadsCmd())
	return cmd
}

// NewSplitGitReadsCmd creates the "split-git-reads" command.
func NewSplitGitReadsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "split-git-reads <enable|disable|status|print>",
		Short: "Keep read-only git status and git diff separate from writes",
		Long: `Enable or disable a user-level instruction asking Copilot CLI to put
read-only git status and git diff in Bash calls separate from writes when
doing so preserves behavior. This does not change hooks or tool permissions.

The instruction applies across repositories. Status reports only whether the
managed file is installed, not whether a running session has loaded it.
Start a new session or restart and resume an existing one to load changes.
Use print to get the text for the GitHub Copilot app's App instructions.`,
		ValidArgs: []string{"enable", "disable", "status", "print"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			switch args[0] {
			case "print":
				_, err := fmt.Fprint(out, copilotinstructions.SplitGitReads)
				return err
			case "status":
				path, installed, err := copilotinstructions.SplitGitReadsStatus()
				if err != nil {
					return fmt.Errorf("check split-git-reads instruction: %w", err)
				}
				if installed {
					_, err = fmt.Fprintf(out, "Installed: %s\n", path)
				} else {
					_, err = fmt.Fprintf(out, "Not installed: %s\n", path)
				}
				return err
			default: // enable or disable
				enable := args[0] == "enable"
				path, changed, err := copilotinstructions.SetSplitGitReads(enable)
				if err != nil {
					return fmt.Errorf("%s split-git-reads instruction: %w", args[0], err)
				}
				if !changed {
					if enable {
						_, err = fmt.Fprintf(out, "Already installed: %s\n", path)
					} else {
						_, err = fmt.Fprintf(out, "Not installed: %s\n", path)
					}
					return err
				}
				action := "Installed"
				if !enable {
					action = "Removed"
				}
				_, err = fmt.Fprintf(out, "%s: %s\n", action, path)
				return err
			}
		},
	}
}
