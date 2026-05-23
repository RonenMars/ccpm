package version

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNext(t *testing.T) {
	cases := []struct {
		cur  string
		bump Bump
		want string
	}{
		{"1.0.0", Patch, "1.0.1"},
		{"1.0.0", Minor, "1.1.0"},
		{"1.0.0", Major, "2.0.0"},
		{"2.5.9", Patch, "2.5.10"},
		{"0.0.1", Major, "1.0.0"},
		{"1.2.3-beta.1", Patch, "1.2.4"}, // prerelease stripped
	}
	for _, c := range cases {
		got, err := Next(c.cur, c.bump)
		if err != nil {
			t.Fatalf("Next(%q,%v) error: %v", c.cur, c.bump, err)
		}
		if got != c.want {
			t.Errorf("Next(%q,%v) = %q, want %q", c.cur, c.bump, got, c.want)
		}
	}
}

func TestNextInvalid(t *testing.T) {
	if _, err := Next("not-semver", Patch); err == nil {
		t.Error("expected error for non-semver")
	}
}

// TestApplyKeyOrderPreserved verifies the bump edits both files surgically,
// preserving key order and leaving other content intact.
func TestApplyKeyOrderPreserved(t *testing.T) {
	dir := t.TempDir()

	pluginRepo := filepath.Join(dir, "plugin")
	marketRepo := filepath.Join(dir, "market")
	mustMkdir(t, filepath.Join(pluginRepo, ".claude-plugin"))
	mustMkdir(t, filepath.Join(marketRepo, ".claude-plugin"))

	pluginJSON := `{
  "name": "my-plugin",
  "version": "1.2.3",
  "description": "test",
  "keywords": ["a", "b"]
}
`
	marketJSON := `{
  "name": "cat",
  "plugins": [
    {
      "name": "other-plugin",
      "source": { "source": "github", "repo": "x/other" },
      "version": "9.9.9"
    },
    {
      "name": "my-plugin",
      "source": { "source": "github", "repo": "x/my" },
      "version": "1.2.3"
    }
  ]
}
`
	mustWrite(t, filepath.Join(pluginRepo, ".claude-plugin", "plugin.json"), pluginJSON)
	mustWrite(t, filepath.Join(marketRepo, ".claude-plugin", "marketplace.json"), marketJSON)

	plan, err := BuildPlan(pluginRepo, marketRepo, Minor)
	if err != nil {
		t.Fatal(err)
	}
	if plan.NextVersion != "1.3.0" {
		t.Fatalf("next = %q, want 1.3.0", plan.NextVersion)
	}
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}

	// plugin.json: version bumped, keys still in order
	pb := mustRead(t, plan.PluginManifest)
	if !contains(pb, `"version": "1.3.0"`) {
		t.Errorf("plugin.json version not bumped: %s", pb)
	}
	// description must still follow version (order preserved)
	if idxOf(pb, `"version"`) > idxOf(pb, `"description"`) {
		t.Error("key order changed in plugin.json")
	}

	// marketplace.json: only my-plugin bumped, other-plugin untouched
	mb := mustRead(t, plan.MarketplaceManifest)
	if !contains(mb, `"version": "1.3.0"`) {
		t.Errorf("marketplace my-plugin not bumped: %s", mb)
	}
	if !contains(mb, `"version": "9.9.9"`) {
		t.Error("other-plugin version was wrongly changed")
	}

	// Both must remain valid JSON
	if err := VerifyJSON(plan.PluginManifest); err != nil {
		t.Errorf("plugin.json invalid: %v", err)
	}
	if err := VerifyJSON(plan.MarketplaceManifest); err != nil {
		t.Errorf("marketplace.json invalid: %v", err)
	}

	// Confirm the bumped entry is specifically my-plugin via real JSON parse
	var cat struct {
		Plugins []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"plugins"`
	}
	_ = json.Unmarshal([]byte(mb), &cat)
	for _, p := range cat.Plugins {
		if p.Name == "my-plugin" && p.Version != "1.3.0" {
			t.Errorf("my-plugin = %s, want 1.3.0", p.Version)
		}
		if p.Name == "other-plugin" && p.Version != "9.9.9" {
			t.Errorf("other-plugin = %s, want 9.9.9 (untouched)", p.Version)
		}
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}
func mustWrite(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}
func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func contains(s, sub string) bool { return idxOf(s, sub) >= 0 }
func idxOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
