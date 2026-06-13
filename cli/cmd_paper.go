package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) paperCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "paper <number>",
		Short: "Fetch a specific NBER working paper by number (e.g. w33100)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			number := args[0]
			a.progressf("fetching paper %s...", number)
			paper, err := a.client.Paper(cmd.Context(), number)
			if err != nil {
				return codeError(exitError, err)
			}
			return a.render(paper)
		},
	}
}
