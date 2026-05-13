package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/backup"
)

func newBackupListCommand(parent *backupOptions) *cobra.Command {
	var (
		instanceRef string
		limit       int
		format      string
	)

	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List recent backup runs.",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			svc, err := openBackupServices(ctx, parent)
			if err != nil {
				return err
			}
			defer svc.Store.Close()

			var instanceID string
			if instanceRef != "" {
				inst, _, err := resolveInstance(ctx, svc.Inventory, instanceRef)
				if err != nil {
					return err
				}
				instanceID = inst.ID
			}

			runs, err := svc.Runs.ListRecent(ctx, instanceID, limit)
			if err != nil {
				return err
			}

			switch format {
			case "", "table":
				return renderBackupTable(cmd.OutOrStdout(), runs)
			case "json":
				return renderBackupJSON(cmd.OutOrStdout(), runs)
			default:
				return fmt.Errorf("unsupported --format %q (table|json)", format)
			}
		},
	}
	cmd.Flags().StringVar(&instanceRef, "instance", "", "Filter by instance id or name.")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum number of runs to return.")
	cmd.Flags().StringVar(&format, "format", "table", "Output format: table or json.")
	return cmd
}

func renderBackupTable(w io.Writer, runs []backup.Run) error {
	if len(runs) == 0 {
		_, err := fmt.Fprintln(w, "(no backup runs)")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "RUN ID\tINSTANCE\tMODE\tSTATUS\tBYTES\tSTARTED\tDURATION\tTRIGGER"); err != nil {
		return err
	}
	for _, r := range runs {
		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
			r.ID,
			r.InstanceID,
			r.Mode,
			r.Status,
			r.BytesTotal,
			formatOptionalTime(r.StartedAt),
			formatDuration(r.StartedAt, r.FinishedAt),
			r.TriggeredBy,
		); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func renderBackupJSON(w io.Writer, runs []backup.Run) error {
	type out struct {
		ID             string     `json:"id"`
		InstanceID     string     `json:"instance_id"`
		Mode           string     `json:"mode"`
		Status         string     `json:"status"`
		BytesTotal     int64      `json:"bytes_total"`
		ArtifactsCount int        `json:"artifacts_count"`
		StartedAt      *time.Time `json:"started_at,omitempty"`
		FinishedAt     *time.Time `json:"finished_at,omitempty"`
		ErrorMessage   string     `json:"error_message,omitempty"`
		TriggeredBy    string     `json:"triggered_by"`
		CreatedAt      time.Time  `json:"created_at"`
	}
	rows := make([]out, 0, len(runs))
	for _, r := range runs {
		rows = append(rows, out{
			ID:             r.ID,
			InstanceID:     r.InstanceID,
			Mode:           string(r.Mode),
			Status:         string(r.Status),
			BytesTotal:     r.BytesTotal,
			ArtifactsCount: r.ArtifactsCount,
			StartedAt:      r.StartedAt,
			FinishedAt:     r.FinishedAt,
			ErrorMessage:   r.ErrorMessage,
			TriggeredBy:    r.TriggeredBy,
			CreatedAt:      r.CreatedAt.UTC(),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rows)
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}

func formatDuration(start, finish *time.Time) string {
	if start == nil || finish == nil {
		return "-"
	}
	d := finish.Sub(*start).Round(time.Millisecond)
	return d.String()
}
