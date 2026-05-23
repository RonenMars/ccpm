// Package version handles reading and bumping plugin versions, keeping the
// marketplace catalog in sync with each plugin's own plugin.json.
package version

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Bump kinds.
type Bump int

const (
	Patch Bump = iota
	Minor
	Major
)

func ParseBump(s string) (Bump, error) {
	switch strings.ToLower(s) {
	case "patch":
		return Patch, nil
	case "minor":
		return Minor, nil
	case "major":
		return Major, nil
	default:
		return Patch, fmt.Errorf("invalid bump %q (want patch|minor|major)", s)
	}
}

// Next computes the next semver string for a bump.
func Next(current string, b Bump) (string, error) {
	// Strip any prerelease/build metadata for the calculation.
	core := current
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("not a semver: %q", current)
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return "", fmt.Errorf("not a semver: %q", current)
	}
	switch b {
	case Major:
		return fmt.Sprintf("%d.0.0", maj+1), nil
	case Minor:
		return fmt.Sprintf("%d.%d.0", maj, min+1), nil
	default:
		return fmt.Sprintf("%d.%d.%d", maj, min, pat+1), nil
	}
}

// pluginManifestPath returns the path to a plugin repo's plugin.json.
func pluginManifestPath(repoPath string) string {
	return filepath.Join(repoPath, ".claude-plugin", "plugin.json")
}

// marketplaceManifestPath returns the path to the marketplace.json.
func marketplaceManifestPath(repoPath string) string {
	return filepath.Join(repoPath, ".claude-plugin", "marketplace.json")
}

// ReadPluginVersion reads the "version" and "name" from a plugin's plugin.json.
func ReadPluginVersion(repoPath string) (name, version string, err error) {
	data, err := os.ReadFile(pluginManifestPath(repoPath))
	if err != nil {
		return "", "", err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return "", "", err
	}
	name, _ = m["name"].(string)
	version, _ = m["version"].(string)
	return name, version, nil
}

// writeJSONPreservingStyle marshals v with 2-space indent and a trailing
// newline (matching how the files were authored). We round-trip through a
// generic map to avoid reordering keys unexpectedly is NOT guaranteed by
// encoding/json (it sorts map keys), so for files where key order matters we
// instead do a targeted string edit. See setJSONStringField below.

// setJSONStringField does a minimal, key-order-preserving edit of a top-level
// string field in a JSON file. It rewrites only the matched "key": "value"
// occurrence, leaving all formatting and ordering intact.
//
// This is deliberately a surgical text edit rather than a full re-marshal,
// because re-marshaling reorders keys and reformats, producing noisy diffs.
func setJSONStringField(path, key, newValue string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)

	// Find "key" then the following quoted string value.
	needle := fmt.Sprintf("%q", key) // includes surrounding quotes
	idx := strings.Index(content, needle)
	if idx < 0 {
		return fmt.Errorf("%s: key %q not found", path, key)
	}
	// After the key, find the colon, then the opening quote of the value.
	rest := content[idx+len(needle):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return fmt.Errorf("%s: malformed near %q", path, key)
	}
	afterColon := rest[colon+1:]
	q1 := strings.IndexByte(afterColon, '"')
	if q1 < 0 {
		return fmt.Errorf("%s: no string value for %q", path, key)
	}
	valStart := colon + 1 + q1 + 1 // index in rest of first char of value
	q2rel := strings.IndexByte(rest[valStart:], '"')
	if q2rel < 0 {
		return fmt.Errorf("%s: unterminated string for %q", path, key)
	}
	valEnd := valStart + q2rel

	// Reconstruct.
	newRest := rest[:valStart] + newValue + rest[valEnd:]
	newContent := content[:idx+len(needle)] + newRest

	return os.WriteFile(path, []byte(newContent), 0o644)
}

// Plan describes the file edits a bump will make, for preview before applying.
type Plan struct {
	PluginRepoPath      string
	MarketplaceRepoPath string
	PluginName          string
	CurrentVersion      string
	NextVersion         string
	// Files that will change.
	PluginManifest      string
	MarketplaceManifest string
}

// BuildPlan computes what a bump would change without writing anything.
// pluginRepoPath is the plugin's repo; marketplaceRepoPath is the catalog repo.
func BuildPlan(pluginRepoPath, marketplaceRepoPath string, b Bump) (*Plan, error) {
	name, cur, err := ReadPluginVersion(pluginRepoPath)
	if err != nil {
		return nil, fmt.Errorf("read plugin manifest: %w", err)
	}
	next, err := Next(cur, b)
	if err != nil {
		return nil, err
	}
	p := &Plan{
		PluginRepoPath:      pluginRepoPath,
		MarketplaceRepoPath: marketplaceRepoPath,
		PluginName:          name,
		CurrentVersion:      cur,
		NextVersion:         next,
		PluginManifest:      pluginManifestPath(pluginRepoPath),
		MarketplaceManifest: marketplaceManifestPath(marketplaceRepoPath),
	}
	return p, nil
}

// Apply writes the plan: bumps plugin.json's version, then updates the matching
// plugin entry's version inside marketplace.json. Both edits preserve key order
// and formatting via surgical string replacement.
func (p *Plan) Apply() error {
	// 1. plugin.json — single top-level "version"
	if err := setJSONStringField(p.PluginManifest, "version", p.NextVersion); err != nil {
		return fmt.Errorf("bump plugin.json: %w", err)
	}

	// 2. marketplace.json — the version field inside this plugin's entry.
	// Entries are objects in a "plugins" array. We locate the entry by its
	// "name" matching the plugin, then bump the "version" within that entry's
	// span. To stay key-order-preserving and avoid re-marshaling the whole
	// catalog, we do a scoped string edit.
	if err := bumpMarketplaceEntry(p.MarketplaceManifest, p.PluginName, p.NextVersion); err != nil {
		return fmt.Errorf("sync marketplace.json: %w", err)
	}
	return nil
}

// bumpMarketplaceEntry finds the plugin entry by name and rewrites its version.
// It validates the file is still valid JSON afterward.
func bumpMarketplaceEntry(path, pluginName, newVersion string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)

	// Locate the entry: find the "name": "<pluginName>" occurrence, then the
	// next "version": "..." after it (within the same object). Marketplace
	// entries put name before version, so scanning forward is correct.
	nameNeedle := fmt.Sprintf("%q: %q", "name", pluginName)
	idx := strings.Index(content, nameNeedle)
	if idx < 0 {
		// Try with flexible whitespace: "name":"x"
		alt := fmt.Sprintf("%q:%q", "name", pluginName)
		idx = strings.Index(content, alt)
		if idx < 0 {
			return fmt.Errorf("plugin %q not found in %s", pluginName, path)
		}
	}

	// From idx, find the next "version" key and rewrite its string value.
	after := content[idx:]
	vKey := fmt.Sprintf("%q", "version")
	vIdx := strings.Index(after, vKey)
	if vIdx < 0 {
		return fmt.Errorf("no version field after plugin %q in %s", pluginName, path)
	}
	// Compute the absolute position and reuse the surgical editor on a slice.
	absVIdx := idx + vIdx
	rest := content[absVIdx+len(vKey):]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return fmt.Errorf("malformed version entry in %s", path)
	}
	afterColon := rest[colon+1:]
	q1 := strings.IndexByte(afterColon, '"')
	if q1 < 0 {
		return fmt.Errorf("version not a string in %s", path)
	}
	valStart := colon + 1 + q1 + 1
	q2rel := strings.IndexByte(rest[valStart:], '"')
	if q2rel < 0 {
		return fmt.Errorf("unterminated version in %s", path)
	}
	valEnd := valStart + q2rel
	newRest := rest[:valStart] + newVersion + rest[valEnd:]
	newContent := content[:absVIdx+len(vKey)] + newRest

	// Validate JSON before writing.
	var sink any
	if err := json.Unmarshal([]byte(newContent), &sink); err != nil {
		return fmt.Errorf("edit would corrupt JSON in %s: %w", path, err)
	}

	return os.WriteFile(path, []byte(newContent), 0o644)
}

// VerifyJSON parses a file to confirm it is valid JSON (used in tests/safety).
func VerifyJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var sink any
	if err := json.Unmarshal(data, &sink); err != nil {
		return err
	}
	// Also confirm it pretty-prints (sanity).
	var buf bytes.Buffer
	return json.Indent(&buf, data, "", "  ")
}
