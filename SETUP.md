# ccpm — Setup & Run Guide

A step-by-step guide to get `ccpm` running on your machine, from prerequisites through your first version bump.

---

## Prerequisites

| Tool | Why | Check | Install (macOS) |
|---|---|---|---|
| **Go 1.23+** | ccpm is a Go program you compile locally | `go version` | `brew install go` |
| **git** | ccpm shells out to git for all operations | `git --version` | preinstalled / `brew install git` |
| A terminal that supports a TUI | The interactive mode needs a real TTY | (any normal terminal: Ghostty, iTerm2, WezTerm) | — |

Verify both are present:

```bash
go version    # want go1.23 or newer
git --version
```

If `go version` reports older than 1.23, upgrade with `brew upgrade go`.

---

## Step 1 — Place the four repos under one parent

ccpm auto-discovers the three managed repos when they're **siblings** of each other (and ideally of ccpm itself). The simplest layout:

```
~/Desktop/dev/personal/
├── ccpm/                    ← the tool
├── npm-registry-manager/    ← plugin
├── npm-package-owner/       ← plugin
└── claude-marketplace/      ← catalog
```

If you already pushed the three repos to GitHub, clone them side by side:

```bash
cd ~/Desktop/dev/personal
git clone https://github.com/RonenMars/npm-registry-manager
git clone https://github.com/RonenMars/npm-package-owner
git clone https://github.com/RonenMars/claude-marketplace
```

Then unzip ccpm into the same parent:

```bash
cd ~/Desktop/dev/personal
unzip ~/Downloads/ccpm.zip       # creates ./ccpm
```

---

## Step 2 — Build ccpm

```bash
cd ~/Desktop/dev/personal/ccpm
go build -o ccpm .
```

This produces a `ccpm` binary in the current directory. First build downloads dependencies (Bubble Tea, Lipgloss, Cobra) — that's normal and only happens once.

Test it ran:

```bash
./ccpm config
```

You should see the three repos discovered with their paths and kind (`plugin` / `marketplace`).

---

## Step 3 — Put ccpm on your PATH (recommended)

So you can run `ccpm` from anywhere instead of `./ccpm`:

```bash
cd ~/Desktop/dev/personal/ccpm
go install .
```

`go install` puts the binary in `$(go env GOPATH)/bin` (usually `~/go/bin`). Make sure that's on your PATH. Add this to your `~/.zshrc` if it isn't already:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
```

Reload and verify:

```bash
source ~/.zshrc
ccpm config       # should work from any directory now
```

---

## Step 4 — Confirm discovery (and fix it if needed)

From the parent directory (or anywhere, once installed):

```bash
ccpm config
```

Expected output:

```
Discovered repos:
  npm-registry-manager   /Users/you/Desktop/dev/personal/npm-registry-manager  [plugin]
  npm-package-owner      /Users/you/Desktop/dev/personal/npm-package-owner      [plugin]
  claude-marketplace     /Users/you/Desktop/dev/personal/claude-marketplace     [marketplace]
```

If a repo shows under **Missing**, point ccpm at it explicitly:

```bash
ccpm config --set npm-registry-manager=/absolute/path/to/npm-registry-manager
```

This writes to `~/.config/ccpm/config.json` and persists across runs.

---

## Step 5 — Run it

### Interactive TUI

```bash
ccpm
```

Keys:

| Key | Action |
|---|---|
| `↑` / `↓` (or `j` / `k`) | Move selection |
| `r` | Refresh git status |
| `p` | Pull all (fast-forward only) |
| `P` | Push all |
| `c` | Commit — prompts for a message, applies to dirty repos |
| `b` | Bump selected plugin's version (patch/minor/major) |
| `t` | Tag/release selected plugin and push the tag |
| `q` | Quit |

`b` and `t` always show a confirmation before changing anything.

### CLI (scriptable)

```bash
ccpm status                          # git status of all three
ccpm pull                            # git pull --ff-only on all
ccpm push                            # git push on all
ccpm commit "message"                # stage + commit dirty repos
ccpm bump npm-package-owner minor    # bump version in plugin.json + catalog
ccpm release npm-package-owner       # tag vX.Y.Z and push
```

Add `-y` / `--yes` to `bump` and `release` to skip confirmation (for scripts/CI).

---

## A complete first run — release a patch

This is the flow the tool was built for. Say you've made changes to `npm-package-owner` and want to ship a patch release:

```bash
# 1. See where things stand
ccpm status

# 2. Bump the version in BOTH plugin.json and the marketplace catalog
ccpm bump npm-package-owner patch
#    → shows a plan (e.g. 0.2.0 -> 0.2.1), asks to confirm

# 3. Commit the change across the affected repos
ccpm commit "chore: release npm-package-owner 0.2.1"

# 4. Push
ccpm push

# 5. Tag the release and push the tag
ccpm release npm-package-owner
#    → creates v0.2.1, pushes it
```

That's it — plugin and catalog stay in sync, tagged, and pushed.

---

## Troubleshooting

**`command not found: ccpm`**
The Go bin directory isn't on your PATH. Run `echo $(go env GOPATH)/bin` and make sure that path is in your `$PATH` (see Step 3).

**`could not open a new TTY`**
You ran the bare `ccpm` (TUI mode) in a non-interactive context (a pipe, CI, etc.). Use the CLI subcommands there instead (`ccpm status`, etc.).

**`no managed repos found`**
ccpm couldn't auto-discover the repos. Either run it from the parent directory of the three repos, or set paths explicitly with `ccpm config --set name=/path`.

**`pull` fails with a merge message**
ccpm uses `--ff-only` on purpose. If a repo has diverged, resolve it manually with regular git, then re-run.

**A repo shows `error` in status**
It's probably not a git repository (no `.git`), or has no commits yet. Initialize/commit it with regular git first.

---

## Updating ccpm later

When you change ccpm's own code:

```bash
cd ~/Desktop/dev/personal/ccpm
git pull            # if you pushed it to GitHub
go install .        # rebuild and reinstall
```
