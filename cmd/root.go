package cmd

import (
	"fmt"
	"os"

	"github.com/RonenMars/ccpm/internal/repos"
	"github.com/RonenMars/ccpm/internal/tui"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "ccpm",
	Short: "Claude Code Plugin Manager — manage the npm plugin repos as a set",
	Long: `ccpm manages the three Claude Code plugin repositories as a unit:
  - npm-registry-manager (plugin)
  - npm-package-owner    (plugin)
  - claude-marketplace   (catalog)

Run with no arguments to open the interactive TUI, or use subcommands
(status, pull, push, commit, bump, release) for scripting.`,
	// No args -> launch TUI
	RunE: func(cmd *cobra.Command, args []string) error {
		found, missing, err := repos.Discover()
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return fmt.Errorf("no managed repos found. Run 'ccpm config' to set paths, " +
				"or run ccpm from a directory whose parent contains the repos")
		}
		return tui.Run(found, missing)
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(pullCmd)
	rootCmd.AddCommand(pushCmd)
	rootCmd.AddCommand(commitCmd)
	rootCmd.AddCommand(bumpCmd)
	rootCmd.AddCommand(releaseCmd)
	rootCmd.AddCommand(configCmd)
}

// resolveRepos is a helper shared by subcommands.
func resolveRepos() ([]repos.Repo, error) {
	found, missing, err := repos.Discover()
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "warning: could not locate: %v\n", missing)
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("no managed repos found")
	}
	return found, nil
}

// findRepo returns the repo with the given name from a slice.
func findRepo(rs []repos.Repo, name string) (repos.Repo, bool) {
	for _, r := range rs {
		if r.Name == name {
			return r, true
		}
	}
	return repos.Repo{}, false
}
