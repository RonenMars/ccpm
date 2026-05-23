// Package tui implements the interactive ccpm interface with Bubble Tea.
package tui

import (
	"fmt"
	"strings"

	"github.com/RonenMars/ccpm/internal/git"
	"github.com/RonenMars/ccpm/internal/repos"
	"github.com/RonenMars/ccpm/internal/version"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("13")).MarginBottom(1)
	repoStyle    = lipgloss.NewStyle().PaddingLeft(2)
	selStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
	cleanStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	dirtyStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	errStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	helpStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).MarginTop(1)
	statusBar    = lipgloss.NewStyle().Foreground(lipgloss.Color("12")).MarginTop(1)
	promptStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("14")).Bold(true)
)

type mode int

const (
	modeList mode = iota
	modeCommitInput
	modeBumpSelect
	modeConfirm
)

type repoRow struct {
	repo   repos.Repo
	status git.Status
	ver    string // for plugins
}

type model struct {
	rows     []repoRow
	missing  []string
	cursor   int
	mode     mode
	message  string // status line
	input    string // text input buffer (commit msg)
	confirm  func() string
	confirmQ string
	bumpKind int // 0 patch 1 minor 2 major
}

type statusMsg struct{ rows []repoRow }
type opDoneMsg struct{ text string }

func Run(found []repos.Repo, missing []string) error {
	m := initialModel(found, missing)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func initialModel(found []repos.Repo, missing []string) model {
	rows := make([]repoRow, len(found))
	for i, r := range found {
		rows[i] = repoRow{repo: r}
	}
	return model{rows: rows, missing: missing, mode: modeList, message: "Press 'r' to refresh status"}
}

func (m model) Init() tea.Cmd {
	return refreshCmd(m.rows)
}

// refreshCmd loads git status (and plugin versions) for all rows.
func refreshCmd(rows []repoRow) tea.Cmd {
	return func() tea.Msg {
		out := make([]repoRow, len(rows))
		for i, row := range rows {
			row.status = git.GetStatus(row.repo.Path)
			if row.repo.Kind == repos.KindPlugin {
				if _, v, err := version.ReadPluginVersion(row.repo.Path); err == nil {
					row.ver = v
				}
			}
			out[i] = row
		}
		return statusMsg{rows: out}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case statusMsg:
		m.rows = msg.rows
		m.message = "Status refreshed"
		return m, nil
	case opDoneMsg:
		m.message = msg.text
		return m, refreshCmd(m.rows)
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.mode {
	case modeCommitInput:
		return m.handleCommitInput(msg)
	case modeBumpSelect:
		return m.handleBumpSelect(msg)
	case modeConfirm:
		return m.handleConfirm(msg)
	}

	// modeList
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case "r":
		m.message = "Refreshing..."
		return m, refreshCmd(m.rows)
	case "p":
		return m, m.pullAll()
	case "P":
		return m, m.pushAll()
	case "c":
		m.mode = modeCommitInput
		m.input = ""
		m.message = "Enter commit message (applies to dirty repos):"
	case "b":
		// bump only valid on a plugin row
		if m.rows[m.cursor].repo.Kind != repos.KindPlugin {
			m.message = errStyle.Render("Bump only applies to plugin repos")
			return m, nil
		}
		m.mode = modeBumpSelect
		m.bumpKind = 0
	case "t":
		// tag/release the selected plugin
		if m.rows[m.cursor].repo.Kind != repos.KindPlugin {
			m.message = errStyle.Render("Release only applies to plugin repos")
			return m, nil
		}
		return m.startReleaseConfirm()
	}
	return m, nil
}

func (m model) handleCommitInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.message = "Commit cancelled"
	case "enter":
		if strings.TrimSpace(m.input) == "" {
			m.message = errStyle.Render("Empty message — cancelled")
			m.mode = modeList
			return m, nil
		}
		message := m.input
		m.mode = modeList
		return m, m.commitAll(message)
	case "backspace":
		if len(m.input) > 0 {
			m.input = m.input[:len(m.input)-1]
		}
	default:
		if len(msg.String()) == 1 {
			m.input += msg.String()
		}
	}
	return m, nil
}

func (m model) handleBumpSelect(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.message = "Bump cancelled"
	case "left", "h":
		if m.bumpKind > 0 {
			m.bumpKind--
		}
	case "right", "l":
		if m.bumpKind < 2 {
			m.bumpKind++
		}
	case "enter":
		return m.startBumpConfirm()
	}
	return m, nil
}

func (m model) handleConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		text := m.confirm()
		m.mode = modeList
		return m, func() tea.Msg { return opDoneMsg{text: text} }
	case "n", "N", "esc", "enter":
		m.mode = modeList
		m.message = "Cancelled"
	}
	return m, nil
}

func (m *model) startBumpConfirm() (tea.Model, tea.Cmd) {
	row := m.rows[m.cursor]
	// find marketplace
	var marketPath string
	for _, r := range m.rows {
		if r.repo.Kind == repos.KindMarketplace {
			marketPath = r.repo.Path
		}
	}
	if marketPath == "" {
		m.mode = modeList
		m.message = errStyle.Render("marketplace repo not found — can't keep versions in sync")
		return m, nil
	}
	b := version.Bump(m.bumpKind)
	plan, err := version.BuildPlan(row.repo.Path, marketPath, b)
	if err != nil {
		m.mode = modeList
		m.message = errStyle.Render(err.Error())
		return m, nil
	}
	m.confirmQ = fmt.Sprintf("Bump %s %s -> %s (plugin.json + marketplace.json)?",
		plan.PluginName, plan.CurrentVersion, plan.NextVersion)
	m.confirm = func() string {
		if err := plan.Apply(); err != nil {
			return errStyle.Render("bump failed: " + err.Error())
		}
		return fmt.Sprintf("Bumped %s to %s (both files)", plan.PluginName, plan.NextVersion)
	}
	m.mode = modeConfirm
	return m, nil
}

func (m *model) startReleaseConfirm() (tea.Model, tea.Cmd) {
	row := m.rows[m.cursor]
	name, ver, err := version.ReadPluginVersion(row.repo.Path)
	if err != nil {
		m.mode = modeList
		m.message = errStyle.Render(err.Error())
		return m, nil
	}
	tag := "v" + ver
	if git.TagExists(row.repo.Path, tag) {
		m.message = errStyle.Render(fmt.Sprintf("tag %s already exists", tag))
		return m, nil
	}
	path := row.repo.Path
	m.confirmQ = fmt.Sprintf("Tag %s %s and push?", name, tag)
	m.confirm = func() string {
		if _, err := git.Tag(path, tag, fmt.Sprintf("%s %s", name, tag)); err != nil {
			return errStyle.Render("tag failed: " + err.Error())
		}
		if _, err := git.PushTags(path); err != nil {
			return errStyle.Render("tagged locally but push failed: " + err.Error())
		}
		return fmt.Sprintf("Released %s %s", name, tag)
	}
	m.mode = modeConfirm
	return m, nil
}

// --- batch ops as commands ---
func (m model) pullAll() tea.Cmd {
	rows := m.rows
	return func() tea.Msg {
		var b strings.Builder
		for _, r := range rows {
			if _, err := git.Pull(r.repo.Path); err != nil {
				b.WriteString(r.repo.Name + ": failed  ")
			} else {
				b.WriteString(r.repo.Name + ": ok  ")
			}
		}
		return opDoneMsg{text: "pull → " + b.String()}
	}
}

func (m model) pushAll() tea.Cmd {
	rows := m.rows
	return func() tea.Msg {
		var b strings.Builder
		for _, r := range rows {
			if _, err := git.Push(r.repo.Path); err != nil {
				b.WriteString(r.repo.Name + ": failed  ")
			} else {
				b.WriteString(r.repo.Name + ": ok  ")
			}
		}
		return opDoneMsg{text: "push → " + b.String()}
	}
}

func (m model) commitAll(message string) tea.Cmd {
	rows := m.rows
	return func() tea.Msg {
		var b strings.Builder
		for _, r := range rows {
			s := git.GetStatus(r.repo.Path)
			if s.Clean {
				continue
			}
			if _, err := git.AddAll(r.repo.Path); err != nil {
				b.WriteString(r.repo.Name + ": add-fail  ")
				continue
			}
			if _, err := git.Commit(r.repo.Path, message); err != nil {
				b.WriteString(r.repo.Name + ": commit-fail  ")
				continue
			}
			b.WriteString(r.repo.Name + ": committed  ")
		}
		res := b.String()
		if res == "" {
			res = "nothing to commit (all clean)"
		}
		return opDoneMsg{text: "commit → " + res}
	}
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("ccpm — Claude Code Plugin Manager"))
	b.WriteString("\n")

	for i, row := range m.rows {
		cursor := "  "
		if i == m.cursor {
			cursor = selStyle.Render("▶ ")
		}
		name := fmt.Sprintf("%-22s", row.repo.Name)
		if i == m.cursor {
			name = selStyle.Render(name)
		}

		var state string
		s := row.status
		switch {
		case s.Err != nil:
			state = errStyle.Render("error: " + s.Err.Error())
		case s.Clean:
			state = cleanStyle.Render("clean")
		default:
			state = dirtyStyle.Render(fmt.Sprintf("dirty (s:%d u:%d ?:%d)", s.Staged, s.Unstaged, s.Untracked))
		}

		sync := ""
		if s.Ahead > 0 {
			sync += fmt.Sprintf(" ↑%d", s.Ahead)
		}
		if s.Behind > 0 {
			sync += fmt.Sprintf(" ↓%d", s.Behind)
		}

		ver := ""
		if row.repo.Kind == repos.KindPlugin && row.ver != "" {
			ver = lipgloss.NewStyle().Foreground(lipgloss.Color("13")).Render(" v" + row.ver)
		}
		kind := lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render("[" + row.repo.Kind.String() + "]")

		line := fmt.Sprintf("%s%s %s %s@%s %s%s", cursor, name, kind, "", s.Branch, state, sync)
		b.WriteString(repoStyle.Render(line + ver))
		b.WriteString("\n")
	}

	if len(m.missing) > 0 {
		b.WriteString(errStyle.Render(fmt.Sprintf("  missing: %s", strings.Join(m.missing, ", "))))
		b.WriteString("\n")
	}

	// Mode-specific footer
	switch m.mode {
	case modeCommitInput:
		b.WriteString(promptStyle.Render("commit msg> ") + m.input + "█\n")
		b.WriteString(helpStyle.Render("enter: commit dirty repos · esc: cancel"))
	case modeBumpSelect:
		kinds := []string{"patch", "minor", "major"}
		var parts []string
		for i, k := range kinds {
			if i == m.bumpKind {
				parts = append(parts, selStyle.Render("["+k+"]"))
			} else {
				parts = append(parts, " "+k+" ")
			}
		}
		b.WriteString(promptStyle.Render("bump: ") + strings.Join(parts, " "))
		b.WriteString("\n")
		b.WriteString(helpStyle.Render("←/→: choose · enter: confirm · esc: cancel"))
	case modeConfirm:
		b.WriteString(promptStyle.Render(m.confirmQ + " "))
		b.WriteString(helpStyle.Render("\ny: yes · n: no"))
	default:
		b.WriteString(statusBar.Render(m.message))
		b.WriteString("\n")
		b.WriteString(helpStyle.Render(
			"↑/↓: move · r: refresh · p: pull · P: push · c: commit · b: bump · t: tag/release · q: quit"))
	}

	return b.String()
}
