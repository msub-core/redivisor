package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/inventory"
)

func newInstanceListCommand(parent *instanceOptions) *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List registered Redis instances.",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			repo, s, err := openInventory(ctx, parent)
			if err != nil {
				return err
			}
			defer s.Close()

			items, err := repo.List(ctx)
			if err != nil {
				return err
			}

			switch format {
			case "table", "":
				return renderInstanceTable(cmd.OutOrStdout(), items)
			case "json":
				return renderInstanceJSON(cmd.OutOrStdout(), items)
			default:
				return fmt.Errorf("unsupported --format %q (table|json)", format)
			}
		},
	}
	cmd.Flags().StringVar(&format, "format", "table", "Output format: table or json.")
	return cmd
}

func renderInstanceTable(w io.Writer, items []inventory.Instance) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(w, "(no instances registered)")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "NAME\tID\tTOPOLOGY\tADDRESS\tTAGS\tCREATED"); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			it.Name,
			it.ID,
			it.Topology,
			describeAddress(it),
			strings.Join(it.Tags, ","),
			it.CreatedAt.UTC().Format(time.RFC3339),
		); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func renderInstanceJSON(w io.Writer, items []inventory.Instance) error {
	type out struct {
		ID        string    `json:"id"`
		Name      string    `json:"name"`
		Topology  string    `json:"topology"`
		Address   string    `json:"address"`
		Tags      []string  `json:"tags,omitempty"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
	}
	rows := make([]out, 0, len(items))
	for _, it := range items {
		rows = append(rows, out{
			ID:        it.ID,
			Name:      it.Name,
			Topology:  string(it.Topology),
			Address:   describeAddress(it),
			Tags:      it.Tags,
			CreatedAt: it.CreatedAt.UTC(),
			UpdatedAt: it.UpdatedAt.UTC(),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rows)
}

// describeAddress returns a single-line summary of the instance's
// connection target. It is purely cosmetic.
func describeAddress(it inventory.Instance) string {
	switch cfg := it.Config.(type) {
	case inventory.StandaloneConfig:
		if cfg.DB != 0 {
			return fmt.Sprintf("%s/db=%d", cfg.Addr, cfg.DB)
		}
		return cfg.Addr
	case inventory.SentinelConfig:
		return fmt.Sprintf("sentinel:%s@%s", cfg.MasterName, strings.Join(cfg.Sentinels, ","))
	case inventory.ClusterConfig:
		return fmt.Sprintf("cluster:%s", strings.Join(cfg.Seeds, ","))
	default:
		return "?"
	}
}
