package cmd

import (
	"fmt"

	"github.com/RonenMars/ccpm/internal/git"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show git status for all managed repos",
	RunE: func(cmd *cobra.Command, args []string) error {
		rs, err := resolveRepos()
		if err != nil {
			return err
		}
		for _, r := range rs {
			s := git.GetStatus(r.Path)
			if s.Err != nil {
				fmt.Printf("%-22s [%s]  ERROR: %v\n", r.Name, r.Kind, s.Err)
				continue
			}
			state := "clean"
			if !s.Clean {
				state = fmt.Sprintf("dirty (staged:%d unstaged:%d untracked:%d)",
					s.Staged, s.Unstaged, s.Untracked)
			}
			sync := ""
			if s.Ahead > 0 {
				sync += fmt.Sprintf(" ↑%d", s.Ahead)
			}
			if s.Behind > 0 {
				sync += fmt.Sprintf(" ↓%d", s.Behind)
			}
			fmt.Printf("%-22s [%-11s] %s@%s  %s%s\n",
				r.Name, r.Kind, "", s.Branch, state, sync)
		}
		return nil
	},
}

var pullCmd = &cobra.Command{
	Use:   "pull",
	Short: "git pull --ff-only on all managed repos",
	RunE: func(cmd *cobra.Command, args []string) error {
		rs, err := resolveRepos()
		if err != nil {
			return err
		}
		for _, r := range rs {
			out, err := git.Pull(r.Path)
			if err != nil {
				fmt.Printf("%-22s FAILED: %v\n", r.Name, err)
				continue
			}
			fmt.Printf("%-22s %s\n", r.Name, firstLine(out))
		}
		return nil
	},
}

var pushCmd = &cobra.Command{
	Use:   "push",
	Short: "git push on all managed repos",
	RunE: func(cmd *cobra.Command, args []string) error {
		rs, err := resolveRepos()
		if err != nil {
			return err
		}
		for _, r := range rs {
			out, err := git.Push(r.Path)
			if err != nil {
				fmt.Printf("%-22s FAILED: %v\n", r.Name, err)
				continue
			}
			msg := firstLine(out)
			if msg == "" {
				msg = "pushed"
			}
			fmt.Printf("%-22s %s\n", r.Name, msg)
		}
		return nil
	},
}

var commitAll bool

var commitCmd = &cobra.Command{
	Use:   "commit <message>",
	Short: "Stage all and commit in repos that have changes",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		rs, err := resolveRepos()
		if err != nil {
			return err
		}
		message := args[0]
		for _, r := range rs {
			s := git.GetStatus(r.Path)
			if s.Clean {
				fmt.Printf("%-22s (clean, skipped)\n", r.Name)
				continue
			}
			if _, err := git.AddAll(r.Path); err != nil {
				fmt.Printf("%-22s add FAILED: %v\n", r.Name, err)
				continue
			}
			if _, err := git.Commit(r.Path, message); err != nil {
				fmt.Printf("%-22s commit FAILED: %v\n", r.Name, err)
				continue
			}
			fmt.Printf("%-22s committed: %s\n", r.Name, message)
		}
		return nil
	},
}

func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
