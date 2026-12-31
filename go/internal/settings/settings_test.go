package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPriority(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "models.env")
	project := filepath.Join(dir, ".env")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(models, "RALPH_MODEL_ANTHROPIC_SONNET=claude-sonnet-5-5\nRALPH_MODEL_OPENROUTER_SONNET=anthropic/claude-sonnet-5.5\n")
	write(project, "RALPH_MODEL_OPENROUTER_SONNET=other/sonnet\nRALPH_TOOL=claude\nRALPH_CODE_MODEL=sonnet\n")

	s, err := Load(models, project, []string{"RALPH_TOOL=pi", "EMPTY="})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, want string }{
		{"RALPH_MODEL_ANTHROPIC_SONNET", "claude-sonnet-5-5"}, // models.env
		{"RALPH_MODEL_OPENROUTER_SONNET", "other/sonnet"},     // .env over models.env
		{"RALPH_TOOL", "pi"},           // environment over .env
		{"RALPH_CODE_MODEL", "sonnet"}, // .env
		{"EMPTY", ""},
		{"UNSET", ""},
	}
	for _, tt := range tests {
		if got := s.Get(tt.name); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
	if _, ok := s.Lookup("EMPTY"); !ok {
		t.Error("EMPTY not set")
	}
	if _, ok := s.Lookup("UNSET"); ok {
		t.Error("UNSET set")
	}

	if _, err := Load(models, filepath.Join(dir, "missing"), nil); err != nil {
		t.Errorf("missing .env: %v", err)
	}
	write(project, "oops\n")
	if _, err := Load(models, project, nil); err == nil || err.Error() != project+":1: not a NAME=value line" {
		t.Errorf("bad .env: %v", err)
	}
}

func TestModelID(t *testing.T) {
	s := Merge(map[string]string{
		"RALPH_MODEL_ANTHROPIC_SONNET":   "claude-sonnet-5-5",
		"RALPH_MODEL_OPENROUTER_SONNET":  "anthropic/claude-sonnet-5.5",
		"RALPH_MODEL_OPENROUTER_KIMI_K2": "moonshotai/kimi-k2",
		"RALPH_MODEL_ANTHROPIC_EMPTY":    "",
	})
	tests := []struct{ provider, model, want string }{
		{"anthropic", "sonnet", "claude-sonnet-5-5"},
		{"openrouter", "sonnet", "anthropic/claude-sonnet-5.5"},
		{"openrouter", "SONNET", "anthropic/claude-sonnet-5.5"},
		{"openrouter", "kimi-k2", "moonshotai/kimi-k2"},
		{"anthropic", "opus", "opus"},
		{"anthropic", "empty", "empty"},
		{"anthropic", "claude-opus-5-5", "claude-opus-5-5"},
		{"openrouter", "anthropic/claude-opus-5.5", "anthropic/claude-opus-5.5"},
	}
	for _, tt := range tests {
		t.Run(tt.provider+"/"+tt.model, func(t *testing.T) {
			if got := s.ModelID(tt.provider, tt.model); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnvMap(t *testing.T) {
	got := EnvMap([]string{"A=1", "B=x=y", "C=", "junk"})
	if len(got) != 3 || got["A"] != "1" || got["B"] != "x=y" || got["C"] != "" {
		t.Fatalf("got %v", got)
	}
}
