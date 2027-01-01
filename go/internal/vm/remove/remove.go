// Package remove deletes a Ralph VM (ralph vm delete): the VM with its snapshots, its SSH config entry and its
// known host key. The SSH key file stays.
package remove

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/proc"
	"github.com/kcopsguru/ralph/internal/vm"
)

// ErrCancelled is returned when the answer to the confirmation is no.
var ErrCancelled = errors.New("cancelled")

// Options are the flags of ralph vm delete.
type Options struct {
	// Name is the VM and its SSH alias.
	Name string
	// Yes skips the confirmation.
	Yes bool
	// Confirm asks a yes/no question.
	Confirm func(question string) (bool, error)
}

// Run deletes the VM, its "Host <name>" entry in ~/.ssh/config (backup: ~/.ssh/config.bak) and its known host
// key, after listing them and asking.
func Run(ctx context.Context, opts Options, out io.Writer) error {
	if err := vm.CheckName(opts.Name); err != nil {
		return err
	}
	for _, c := range []string{"multipass", "ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(c); err != nil {
			return fmt.Errorf("missing command: %s", c)
		}
	}
	instances, err := vm.List(ctx)
	if err != nil {
		return err
	}
	instance, exists := vm.Find(instances, opts.Name)

	sshDir, err := vm.SSHDir()
	if err != nil {
		return err
	}
	configPath := filepath.Join(sshDir, "config")
	config, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read ~/.ssh/config: %w", err)
	}
	hasHost := vm.HasHost(string(config), opts.Name)
	key := ""
	if hasHost {
		key, _ = vm.IdentityFile(ctx, opts.Name) // only shown as kept
	}
	if !exists && !hasHost {
		return fmt.Errorf("nothing to remove: no VM '%s' and no 'Host %s' in ~/.ssh/config", opts.Name, opts.Name)
	}

	p := printer.New(out)
	p.Println("Remove:")
	if exists {
		p.Printf("  VM '%s' (%s) and its snapshots\n", opts.Name, instance.State)
	}
	if hasHost {
		p.Printf("  'Host %s' in ~/.ssh/config\n", opts.Name)
	}
	if key != "" {
		p.Println("Keep:")
		p.Printf("  SSH key %s\n", vm.ShortHome(key))
	}
	if err := p.Err(); err != nil {
		return err
	}
	if !opts.Yes {
		ok, err := opts.Confirm("Continue?")
		if err != nil {
			return err
		}
		if !ok {
			return ErrCancelled
		}
	}

	vm.CloseSSH(ctx, opts.Name)
	if exists {
		if err := proc.Run(ctx, proc.Options{}, out, out, "multipass", "delete", "--purge", opts.Name); err != nil {
			return err
		}
		p.Printf("==> Deleted VM '%s'\n", opts.Name)
	}
	if hasHost {
		if err := removeHost(configPath, config, opts.Name); err != nil {
			return err
		}
		p.Printf("==> Removed 'Host %s' from ~/.ssh/config (backup: ~/.ssh/config.bak)\n", opts.Name)
	}
	vm.ForgetHostKey(ctx, opts.Name)
	p.Printf("Removed '%s'.\n", opts.Name)
	return p.Err()
}

// removeHost writes a backup of the SSH config to config.bak, then the config without the VM's entry. Writing
// into the file keeps its permissions (and a symlink, if it is one).
func removeHost(path string, config []byte, name string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read ~/.ssh/config: %w", err)
	}
	if err := os.WriteFile(path+".bak", config, info.Mode().Perm()); err != nil {
		return fmt.Errorf("back up ~/.ssh/config: %w", err)
	}
	if err := os.WriteFile(path, []byte(vm.RemoveHost(string(config), name)), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write ~/.ssh/config: %w", err)
	}
	return nil
}
