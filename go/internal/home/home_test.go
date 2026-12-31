package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a folder with the given files ("x/" = a folder) and returns its real path.
func repo(t *testing.T, files ...string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		path := filepath.Join(dir, f)
		if strings.HasSuffix(f, "/") {
			err = os.MkdirAll(path, 0o755)
		} else {
			err = os.MkdirAll(filepath.Dir(path), 0o755)
			if err == nil {
				err = os.WriteFile(path, []byte("x"), 0o755)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResolve(t *testing.T) {
	good := repo(t, "models.env", "skills/", "bin/ralph")
	link := repo(t)
	if err := os.Symlink(filepath.Join(good, "bin", "ralph"), filepath.Join(link, "ralph")); err != nil {
		t.Fatal(err)
	}
	noModels := repo(t, "skills/", "bin/ralph")
	noSkills := repo(t, "models.env", "bin/ralph")
	skillsFile := repo(t, "models.env", "skills", "bin/ralph")
	modelsDir := repo(t, "models.env/", "skills/", "bin/ralph")

	tests := []struct {
		name, env, exe string
		want           string // the repo, or the start of the error
	}{
		{"default", "", filepath.Join(good, "bin", "ralph"), good},
		{"through a symlink", "", filepath.Join(link, "ralph"), good},
		{"override", good, filepath.Join(noModels, "bin", "ralph"), good},
		{"override, not a repo", noModels, filepath.Join(good, "bin", "ralph"), "RALPH_HOME " + noModels + " is not a ralph repo (no models.env / skills/)"},
		{"no models.env", "", filepath.Join(noModels, "bin", "ralph"), "RALPH_HOME " + noModels + " is not"},
		{"no skills/", "", filepath.Join(noSkills, "bin", "ralph"), "RALPH_HOME " + noSkills + " is not"},
		{"skills is a file", "", filepath.Join(skillsFile, "bin", "ralph"), "RALPH_HOME " + skillsFile + " is not"},
		{"models.env is a folder", "", filepath.Join(modelsDir, "bin", "ralph"), "RALPH_HOME " + modelsDir + " is not"},
		{"binary not found", "", filepath.Join(good, "bin", "missing"), "find the ralph binary: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := Resolve(tt.env, tt.exe)
			if err != nil {
				if !strings.HasPrefix(err.Error(), tt.want) {
					t.Fatalf("error %q, want %q", err, tt.want)
				}
				return
			}
			if h.Dir != tt.want {
				t.Fatalf("Dir %q, want %q", h.Dir, tt.want)
			}
		})
	}
}

func TestResolveRelativeOverride(t *testing.T) {
	good := repo(t, "models.env", "skills/")
	t.Chdir(filepath.Dir(good))
	h, err := Resolve(filepath.Base(good), "/nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	if h.Dir != good {
		t.Fatalf("Dir %q, want %q", h.Dir, good)
	}
}

func TestPaths(t *testing.T) {
	h := Home{Dir: "/r"}
	tests := []struct{ got, want string }{
		{h.ModelsEnv(), "/r/models.env"},
		{h.Skills(), "/r/skills"},
		{h.VMHome(), "/r/vm/home"},
		{h.CloudInit(), "/r/vm/cloud-init.yaml"},
		{h.Path("bin", "ralph"), "/r/bin/ralph"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
