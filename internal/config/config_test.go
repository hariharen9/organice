package config

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestLoadPointerBooleans(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ".organice.yaml")
	content := `
ai:
  model: "mistral"
engine:
  verify: false
  move: true
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if !cfg.AI.Enabled {
		t.Errorf("expected AI.Enabled to remain true when omitted in YAML")
	}
	if cfg.AI.Model != "mistral" {
		t.Errorf("expected AI.Model=mistral, got %q", cfg.AI.Model)
	}
	if cfg.Engine.Verify {
		t.Errorf("expected Engine.Verify=false when explicitly set in YAML")
	}
	if !cfg.Engine.MoveMode {
		t.Errorf("expected Engine.MoveMode=true")
	}
}

func TestCategoryNamesSorted(t *testing.T) {
	cfg := Default()
	names := cfg.CategoryNames()
	if !sort.StringsAreSorted(names) {
		t.Fatalf("expected CategoryNames to be sorted, got %v", names)
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	cfg := Default()
	cfg.Engine.DedupMode = "banana"
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for invalid dedup mode")
	}

	cfg = Default()
	cfg.Engine.Template = "{category}/{bogus}"
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for unknown template token")
	}

	cfg = Default()
	cfg.AI.Endpoint = "ftp://localhost:11434"
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for non-http endpoint")
	}

	cfg = Default()
	cfg.AI.MinConfidence = 1.5
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for min_confidence > 1")
	}
}

func TestIsSensitive(t *testing.T) {
	sensitive := []string{".env", ".env.production", "id_rsa", "server.key", "cert.pem", "aws_credentials.json", "my_secret.txt"}
	for _, name := range sensitive {
		if !IsSensitive(name) {
			t.Errorf("expected %q to be sensitive", name)
		}
	}
	safe := []string{"report.pdf", "notes.txt", "photo.jpg"}
	for _, name := range safe {
		if IsSensitive(name) {
			t.Errorf("expected %q not to be sensitive", name)
		}
	}
}
