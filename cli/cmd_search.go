package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search NBER working papers by keyword",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			n := a.effectiveLimit(10)
			a.progressf("searching for %q...", query)
			papers, err := a.client.Search(cmd.Context(), query, n)
			if err != nil {
				return codeError(exitError, err)
			}
			if len(papers) == 0 {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "no results")
				return codeError(exitNoData, nil)
			}
			return a.renderOrEmpty(papers, len(papers))
		},
	}
}
