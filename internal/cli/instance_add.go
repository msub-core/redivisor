package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lee101570/redivisor/internal/inventory"
)

type instanceAddOptions struct {
	name          string
	addr          string
	db            int
	username      string
	password      string
	passwordStdin bool
	tags          []string
}

func newInstanceAddCommand(parent *instanceOptions) *cobra.Command {
	o := &instanceAddOptions{}

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Register a Standalone Redis instance.",
		Long: "Registers a Standalone Redis instance. Sentinel and Cluster topologies " +
			"land in a later milestone — for now, --topology is implicitly 'standalone'.\n\n" +
			"Prefer --password-stdin over --password for non-interactive use; values passed " +
			"on the command line are visible to other users via /proc.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()

			password, err := resolvePassword(cmd.InOrStdin(), o.password, o.passwordStdin)
			if err != nil {
				return err
			}

			repo, s, err := openInventory(ctx, parent)
			if err != nil {
				return err
			}
			defer s.Close()

			inst := inventory.Instance{
				Name:     o.name,
				Topology: inventory.TopologyStandalone,
				Config:   inventory.StandaloneConfig{Addr: o.addr, DB: o.db},
				Tags:     cleanTags(o.tags),
			}
			creds := inventory.Credentials{Username: o.username, Password: password}

			id, err := repo.Create(ctx, inst, creds)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "registered %s (%s)\n", inst.Name, id)
			return nil
		},
	}

	cmd.Flags().StringVar(&o.name, "name", "", "Instance name (must be unique).")
	cmd.Flags().StringVar(&o.addr, "addr", "", "Redis address, host:port (e.g. 127.0.0.1:6379).")
	cmd.Flags().IntVar(&o.db, "db", 0, "Redis logical database number.")
	cmd.Flags().StringVar(&o.username, "username", "", "Redis ACL username (Redis 6+, optional).")
	cmd.Flags().StringVar(&o.password, "password", "",
		"Redis password. Prefer --password-stdin for non-interactive use.")
	cmd.Flags().BoolVar(&o.passwordStdin, "password-stdin", false,
		"Read the password from standard input.")
	cmd.Flags().StringSliceVar(&o.tags, "tag", nil, "Tag to attach to the instance (repeatable).")

	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("addr")
	cmd.MarkFlagsMutuallyExclusive("password", "password-stdin")

	return cmd
}

func resolvePassword(stdin io.Reader, flag string, fromStdin bool) (string, error) {
	if !fromStdin {
		return flag, nil
	}
	br := bufio.NewReader(stdin)
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password from stdin: %w", err)
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" {
		return "", errors.New("--password-stdin: empty password")
	}
	return pw, nil
}

func cleanTags(tags []string) []string {
	out := tags[:0]
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
