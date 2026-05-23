package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/RonenMars/ccpm/internal/git"
	"github.com/RonenMars/ccpm/internal/repos"
	"github.com/RonenMars/ccpm/internal/version"
	"github.com/spf13/cobra"
)

var bumpYes bool

var bumpCmd = &cobra.Command{
	Use:   "bump <plugin-name> <patch|minor|major>",
	Short: "Bump a plugin's version in BOTH plugin.json and the marketplace catalog",
	Long: `Bumps a plugin's version in its own plugin.json AND updates the matching
entry's version in claude-marketplace's marketplace.json, keeping them in sync.

Shows a plan and asks for confirmation before writing (use --yes to skip).`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		pluginName := args[0]
		b, err := version.ParseBump(args[1])
		if err != nil {
			return err
		}

		rs, err := resolveRepos()
		if err != nil {
			return err
		}

		plugin, ok := findRepo(rs, pluginName)
		if !ok || plugin.Kind != repos.KindPlugin {
			return fmt.Errorf("%q is not a known plugin repo", pluginName)
		}
		market, ok := findMarketplace(rs)
		if !ok {
			return fmt.Errorf("marketplace repo (claude-marketplace) not found — needed to keep versions in sync")
		}

		plan, err := version.BuildPlan(plugin.Path, market.Path, b)
		if err != nil {
			return err
		}

		fmt.Println("BUMP PLAN")
		fmt.Println("=========")
		fmt.Printf("  plugin:        %s\n", plan.PluginName)
		fmt.Printf("  version:       %s -> %s\n", plan.CurrentVersion, plan.NextVersion)
		fmt.Printf("  will edit:\n")
		fmt.Printf("    1. %s\n", plan.PluginManifest)
		fmt.Printf("    2. %s  (entry for %s)\n", plan.MarketplaceManifest, plan.PluginName)
		fmt.Println()

		if !bumpYes && !confirm("Apply this bump?") {
			fmt.Println("Aborted.")
			return nil
		}

		if err := plan.Apply(); err != nil {
			return err
		}
		fmt.Printf("Done: %s is now %s (both files updated).\n", plan.PluginName, plan.NextVersion)
		fmt.Println("Tip: commit both repos, then 'ccpm release' to tag.")
		return nil
	},
}

var releaseYes bool

var releaseCmd = &cobra.Command{
	Use:   "release <plugin-name>",
	Short: "Tag a plugin's current version (vX.Y.Z) and push the tag",
	Long: `Reads the plugin's current version from plugin.json, creates an annotated
git tag vX.Y.Z in the plugin repo, and pushes it. Asks for confirmation.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pluginName := args[0]
		rs, err := resolveRepos()
		if err != nil {
			return err
		}
		plugin, ok := findRepo(rs, pluginName)
		if !ok || plugin.Kind != repos.KindPlugin {
			return fmt.Errorf("%q is not a known plugin repo", pluginName)
		}

		name, ver, err := version.ReadPluginVersion(plugin.Path)
		if err != nil {
			return err
		}
		tag := "v" + ver

		if git.TagExists(plugin.Path, tag) {
			return fmt.Errorf("tag %s already exists in %s", tag, name)
		}

		fmt.Println("RELEASE PLAN")
		fmt.Println("============")
		fmt.Printf("  plugin:  %s\n", name)
		fmt.Printf("  tag:     %s\n", tag)
		fmt.Printf("  actions: git tag -a %s  +  git push --tags\n", tag)
		fmt.Println()

		if !releaseYes && !confirm("Create and push this tag?") {
			fmt.Println("Aborted.")
			return nil
		}

		if _, err := git.Tag(plugin.Path, tag, fmt.Sprintf("%s %s", name, tag)); err != nil {
			return err
		}
		if _, err := git.PushTags(plugin.Path); err != nil {
			return fmt.Errorf("tag created locally but push failed: %w", err)
		}
		fmt.Printf("Released %s %s.\n", name, tag)
		return nil
	},
}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or set repo paths",
	Long:  `With no args, prints discovered repo paths. Use --set name=path to override.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		setVal, _ := cmd.Flags().GetString("set")
		if setVal != "" {
			parts := strings.SplitN(setVal, "=", 2)
			if len(parts) != 2 {
				return fmt.Errorf("--set expects name=path")
			}
			name, path := parts[0], parts[1]
			valid := false
			for _, n := range repos.ManagedNames {
				if n == name {
					valid = true
				}
			}
			if !valid {
				return fmt.Errorf("unknown repo name %q (want one of %v)", name, repos.ManagedNames)
			}
			// Load, set, save
			cfg := &repos.Config{Paths: map[string]string{}}
			if existing, _, err := repos.Discover(); err == nil {
				for _, r := range existing {
					cfg.Paths[r.Name] = r.Path
				}
			}
			cfg.Paths[name] = path
			if err := repos.SaveConfig(cfg); err != nil {
				return err
			}
			fmt.Printf("Set %s = %s\n", name, path)
			return nil
		}

		found, missing, err := repos.Discover()
		if err != nil {
			return err
		}
		fmt.Println("Discovered repos:")
		for _, r := range found {
			fmt.Printf("  %-22s %s  [%s]\n", r.Name, r.Path, r.Kind)
		}
		if len(missing) > 0 {
			fmt.Println("Missing:")
			for _, m := range missing {
				fmt.Printf("  %-22s (not found — set with: ccpm config --set %s=/path)\n", m, m)
			}
		}
		return nil
	},
}

func init() {
	bumpCmd.Flags().BoolVarP(&bumpYes, "yes", "y", false, "skip confirmation")
	releaseCmd.Flags().BoolVarP(&releaseYes, "yes", "y", false, "skip confirmation")
	configCmd.Flags().String("set", "", "set a repo path: name=/abs/path")
}

func findMarketplace(rs []repos.Repo) (repos.Repo, bool) {
	for _, r := range rs {
		if r.Kind == repos.KindMarketplace {
			return r, true
		}
	}
	return repos.Repo{}, false
}

func confirm(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}
