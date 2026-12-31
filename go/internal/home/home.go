// Package home finds RALPH_HOME, the ralph repo with skills/, models.env and the VM files.
package home

import (
	"fmt"
	"os"
	"path/filepath"
)

// Home is a ralph repo.
type Home struct {
	// Dir is the repo's absolute path.
	Dir string
}

// Find returns RALPH_HOME: the RALPH_HOME environment variable, else the folder above the one holding the
// running binary, after following symlinks (<home>/bin/ralph).
func Find() (Home, error) {
	exe, err := os.Executable()
	if err != nil {
		return Home{}, fmt.Errorf("find the ralph binary: %w", err)
	}
	return Resolve(os.Getenv("RALPH_HOME"), exe)
}

// Resolve returns the ralph repo env names, or, when env is empty, the folder above the one holding exe after
// following symlinks. The folder must hold models.env and skills/.
func Resolve(env, exe string) (Home, error) {
	dir := env
	if dir == "" {
		resolved, err := filepath.EvalSymlinks(exe)
		if err != nil {
			return Home{}, fmt.Errorf("find the ralph binary: %w", err)
		}
		dir = filepath.Dir(filepath.Dir(resolved))
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Home{}, fmt.Errorf("RALPH_HOME %s: %w", dir, err)
	}
	h := Home{Dir: dir}
	if !isFile(h.ModelsEnv()) || !isDir(h.Skills()) {
		return Home{}, fmt.Errorf("RALPH_HOME %s is not a ralph repo (no models.env / skills/)", dir)
	}
	return h, nil
}

// Path joins elem to the repo's path.
func (h Home) Path(elem ...string) string {
	return filepath.Join(append([]string{h.Dir}, elem...)...)
}

// ModelsEnv is the path of models.env, the model aliases.
func (h Home) ModelsEnv() string { return h.Path("models.env") }

// Skills is the path of the skills folder.
func (h Home) Skills() string { return h.Path("skills") }

// VMHome is the path of vm/home, the files copied to the home folder of a Ralph VM.
func (h Home) VMHome() string { return h.Path("vm", "home") }

// CloudInit is the path of vm/cloud-init.yaml, used to create a Ralph VM.
func (h Home) CloudInit() string { return h.Path("vm", "cloud-init.yaml") }

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
