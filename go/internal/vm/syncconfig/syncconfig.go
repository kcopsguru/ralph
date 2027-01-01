// Package syncconfig copies the files in vm/home/ into a Ralph VM (ralph vm sync-config).
package syncconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/vm"
)

// Options are the flags of ralph vm sync-config.
type Options struct {
	// Name is the VM and its SSH alias.
	Name string
}

// Run copies vm/home/ into the VM's home folder, with __PROXY__ replaced by the proxy address.
func Run(ctx context.Context, h home.Home, opts Options, out io.Writer) error {
	if err := vm.CheckName(opts.Name); err != nil {
		return err
	}
	for _, c := range []string{"rsync", "ssh"} {
		if _, err := exec.LookPath(c); err != nil {
			return fmt.Errorf("missing command: %s", c)
		}
	}
	files, err := ReadFiles(h.VMHome())
	if err != nil {
		return err
	}
	if err := CheckFiles(files); err != nil {
		return err
	}
	gw, err := vm.Gateway(ctx, opts.Name)
	if err != nil {
		return fmt.Errorf("cannot reach %s over SSH (multipass start %s; ssh %s)", opts.Name, opts.Name, opts.Name)
	}
	if gw == "" {
		return fmt.Errorf("no default gateway in %s", opts.Name)
	}

	stage, err := os.MkdirTemp("", "ralph-sync-config-")
	if err != nil {
		return fmt.Errorf("create a staging folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }() // a leftover temp folder is harmless
	for _, f := range files {
		path := filepath.Join(stage, f.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("stage %s: %w", f.Path, err)
		}
		if err := os.WriteFile(path, ReplaceProxy(f.Data, ProxyURL(gw)), 0o644); err != nil {
			return fmt.Errorf("stage %s: %w", f.Path, err)
		}
	}
	if err := vm.Rsync(ctx, stage, opts.Name, ""); err != nil {
		return fmt.Errorf("copy to %s: %w", opts.Name, err)
	}

	p := printer.New(out)
	p.Printf("Synced to %s:\n", opts.Name)
	for _, f := range files {
		p.Printf("  ~/%s\n", f.Path)
	}
	return p.Err()
}

// File is a file in vm/home/.
type File struct {
	// Path is relative to vm/home/.
	Path string
	Data []byte
}

// ReadFiles returns the files under dir (without .DS_Store), sorted by path.
func ReadFiles(dir string) ([]File, error) {
	var files []File
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || d.Name() == ".DS_Store" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, File{Path: filepath.ToSlash(rel), Data: data})
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no files in %s", dir)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

var secret = regexp.MustCompile(`ANTHROPIC_(BASE_URL|API_KEY|AUTH_TOKEN)|CLAUDE_CODE_OAUTH_TOKEN|apiKeyHelper|sk-(ant|or)-`)

// CheckFiles stops on invalid JSON and on secrets or provider settings: keys stay on the host, and the loop
// sets the provider variables for each run. The only apiKey allowed is the dummy "via-proxy".
func CheckFiles(files []File) error {
	var bad []string
	for _, f := range files {
		found := secret.Match(f.Data)
		if strings.HasSuffix(f.Path, ".json") {
			var v any
			if err := json.Unmarshal(f.Data, &v); err != nil {
				return fmt.Errorf("invalid JSON: vm/home/%s", f.Path)
			}
			found = found || hasRealAPIKey(v)
		}
		if found {
			bad = append(bad, f.Path)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf(`secrets or provider settings in vm/home: %s (only the dummy apiKey "via-proxy" is allowed)`,
			strings.Join(bad, " "))
	}
	return nil
}

// hasRealAPIKey reports whether an object anywhere in v has an apiKey other than "via-proxy".
func hasRealAPIKey(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		if key, ok := v["apiKey"]; ok && key != "via-proxy" {
			return true
		}
		for _, child := range v {
			if hasRealAPIKey(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if hasRealAPIKey(child) {
				return true
			}
		}
	}
	return false
}

// ProxyURL is the proxy address for a VM whose default gateway is gw.
func ProxyURL(gw string) string { return "http://" + gw }

// ReplaceProxy replaces every __PROXY__ in data with proxy.
func ReplaceProxy(data []byte, proxy string) []byte {
	return bytes.ReplaceAll(data, []byte("__PROXY__"), []byte(proxy))
}
