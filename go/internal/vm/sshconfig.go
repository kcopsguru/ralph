package vm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kcopsguru/ralph/internal/proc"
)

// SSHDir returns ~/.ssh.
func SSHDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home folder: %w", err)
	}
	return filepath.Join(home, ".ssh"), nil
}

// HasHost reports whether an SSH config has a "Host <name>" line.
func HasHost(config, name string) bool {
	for _, line := range strings.Split(config, "\n") {
		if line == "Host "+name {
			return true
		}
	}
	return false
}

// HostBlock is the SSH config entry of a VM: user ubuntu, the key, and a ProxyCommand that connects to the
// VM's current address on the Multipass network (prefix "192.168.252.").
func HostBlock(name, key, prefix string) string {
	return fmt.Sprintf(`
Host %s
  User ubuntu
  IdentityFile %s
  IdentitiesOnly yes
  ProxyCommand nc $(multipass list --format json | jq -r '.list[] | select(.name == "%%n") | .ipv4[] | select(startswith("%s"))' | head -n1) %%p
  ControlMaster auto
  ControlPath ~/.ssh/cm-%%r@%%h:%%p
  ControlPersist 10m
`, name, key, prefix)
}

// RemoveHost removes the "Host <name>" entry from an SSH config: from that line to the next Host or Match line,
// with the blank lines in front of it.
func RemoveHost(config, name string) string {
	var out, blanks []string
	skip := false
	lines := strings.Split(config, "\n")
	trailingNewline := strings.HasSuffix(config, "\n")
	if trailingNewline {
		lines = lines[:len(lines)-1]
	}
	for _, line := range lines {
		blank := strings.TrimSpace(line) == ""
		switch {
		case line == "Host "+name:
			skip, blanks = true, nil
			continue
		case skip && (strings.HasPrefix(line, "Host ") || strings.HasPrefix(line, "Host\t") ||
			strings.HasPrefix(line, "Match ") || strings.HasPrefix(line, "Match\t")):
			skip = false
		case skip:
			if blank {
				blanks = append(blanks, line)
			} else {
				blanks = nil
			}
			continue
		}
		if blank {
			blanks = append(blanks, line)
			continue
		}
		out = append(out, blanks...)
		out = append(out, line)
		blanks = nil
	}
	result := strings.Join(out, "\n")
	if trailingNewline && len(out) > 0 {
		result += "\n"
	}
	return result
}

// IdentityFile returns the first IdentityFile ssh uses for the alias name (ssh -G), with ~ expanded.
func IdentityFile(ctx context.Context, name string) (string, error) {
	out, err := proc.Output(ctx, proc.Options{}, "ssh", "-G", name)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		if key, value, ok := strings.Cut(line, " "); ok && key == "identityfile" {
			return ExpandHome(strings.TrimSpace(value))
		}
	}
	return "", nil
}

// ExpandHome replaces a leading ~ with the home folder.
func ExpandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home folder: %w", err)
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
}

// ShortHome replaces the home folder at the start of path with ~.
func ShortHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+"/") {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// ForgetHostKey removes the VM's entries from ~/.ssh/known_hosts (none is fine).
func ForgetHostKey(ctx context.Context, name string) {
	dir, err := SSHDir()
	if err != nil {
		return
	}
	_, _ = proc.Output(ctx, proc.Options{}, "ssh-keygen", "-R", name, "-f", filepath.Join(dir, "known_hosts"))
}
