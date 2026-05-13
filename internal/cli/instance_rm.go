package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

func newInstanceRemoveCommand(parent *instanceOptions) *cobra.Command {
	var assumeYes bool

	cmd := &cobra.Command{
		Use:     "rm <id|name>",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove a registered instance (soft delete).",
		Long: "Marks the instance as deleted. The row is retained for audit purposes; a " +
			"future garbage-collection pass will remove it permanently.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !assumeYes {
				return errors.New("refusing to remove without --yes (this hides the instance)")
			}

			ctx := cmd.Context()
			repo, s, err := openInventory(ctx, parent)
			if err != nil {
				return err
			}
			defer s.Close()

			inst, _, err := resolveInstance(ctx, repo, args[0])
			if err != nil {
				return err
			}
			if err := repo.SoftDelete(ctx, inst.ID); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %s (%s)\n", inst.Name, inst.ID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&assumeYes, "yes", false, "Confirm the removal.")
	return cmd
}
