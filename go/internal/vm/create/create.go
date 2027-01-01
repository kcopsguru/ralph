// Package create creates a Ralph VM (ralph vm create): an SSH key, the VM launched with vm/cloud-init.yaml, an
// SSH config entry and the files of vm/home/.
package create

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/proc"
	"github.com/kcopsguru/ralph/internal/vm"
	"github.com/kcopsguru/ralph/internal/vm/syncconfig"
)

// Options are the flags of ralph vm create.
type Options struct {
	// Name is the VM and its SSH alias.
	Name string
	// Image is the Ubuntu image.
	Image string
	// Key is the SSH private key; empty = the key of an existing "Host <name>" entry, else a new one.
	Key    string
	CPUs   int
	Memory string
	Disk   string
}

// Run creates the VM.
func Run(ctx context.Context, h home.Home, opts Options, out io.Writer) error {
	if err := vm.CheckName(opts.Name); err != nil {
		return err
	}
	for _, c := range []string{"multipass", "jq", "nc", "ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(c); err != nil {
			return fmt.Errorf("missing command: %s", c)
		}
	}
	instances, err := vm.List(ctx)
	if err != nil {
		return err
	}
	if _, ok := vm.Find(instances, opts.Name); ok {
		return fmt.Errorf("VM '%s' already exists", opts.Name)
	}
	p := printer.New(out)

	sshDir, err := vm.SSHDir()
	if err != nil {
		return err
	}
	configPath := filepath.Join(sshDir, "config")
	aliasKey, err := existingAliasKey(ctx, configPath, opts.Name)
	if err != nil {
		return err
	}
	key, err := chooseKey(ctx, p, opts, sshDir, aliasKey)
	if err != nil {
		return err
	}

	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		return fmt.Errorf("read %s.pub: %w", vm.ShortHome(key), err)
	}
	template, err := os.ReadFile(h.CloudInit())
	if err != nil {
		return fmt.Errorf("read the cloud-init file: %w", err)
	}
	cloudInit, err := CloudInit(string(template), string(pub))
	if err != nil {
		return fmt.Errorf("%w: %s.pub", err, vm.ShortHome(key))
	}
	ciFile, err := os.CreateTemp("", "ralph-cloud-init-*.yaml")
	if err != nil {
		return fmt.Errorf("write the cloud-init file: %w", err)
	}
	defer func() { _ = os.Remove(ciFile.Name()) }()
	if _, err := ciFile.WriteString(cloudInit); err != nil {
		return errors.Join(fmt.Errorf("write the cloud-init file: %w", err), ciFile.Close())
	}
	if err := ciFile.Close(); err != nil {
		return fmt.Errorf("write the cloud-init file: %w", err)
	}

	p.Printf("==> Launching %s (%s, %d CPUs, %s, %s); cloud-init takes 10–20 min\n",
		opts.Name, opts.Image, opts.CPUs, opts.Memory, opts.Disk)
	p.Printf("    Log: multipass exec %s -- tail -f /var/log/cloud-init-output.log\n", opts.Name)
	if err := p.Err(); err != nil {
		return err
	}
	launchErr := proc.Run(ctx, proc.Options{}, out, out, "multipass", "launch", opts.Image, "--name", opts.Name,
		"--cpus", strconv.Itoa(opts.CPUs), "--memory", opts.Memory, "--disk", opts.Disk,
		"--timeout", "1800", "--cloud-init", ciFile.Name())
	instances, err = vm.List(ctx)
	if err != nil {
		return err
	}
	instance, ok := vm.Find(instances, opts.Name)
	if launchErr != nil {
		if !ok {
			return fmt.Errorf("launch failed: %w", launchErr)
		}
		p.Printf("Note: launch timed out or failed; cloud-init may still be running. Check: multipass exec %s -- cloud-init status\n", opts.Name)
	}
	vm.ForgetHostKey(ctx, opts.Name) // the host key of an earlier VM with this name
	vm.CloseSSH(ctx, opts.Name)      // and any shared connection to it

	if aliasKey == "" {
		hostIPs, err := vm.HostIPs()
		if err != nil {
			return err
		}
		_, prefix, ok := vm.HostAddr(instance.IPv4, hostIPs)
		if !ok {
			return fmt.Errorf("could not detect the Multipass network; add 'Host %s' to ~/.ssh/config by hand", opts.Name)
		}
		if err := appendHost(configPath, vm.HostBlock(opts.Name, key, prefix)); err != nil {
			return err
		}
		p.Printf("==> Added 'Host %s' to ~/.ssh/config\n", opts.Name)
	}

	p.Printf("==> Syncing vm/home/ to %s\n", opts.Name)
	if err := syncconfig.Run(ctx, h, syncconfig.Options{Name: opts.Name}, out); err != nil {
		p.Printf("Note: config sync failed (%v). Retry: ralph vm sync-config --name %s\n", err, opts.Name)
	}
	p.Printf("\nCreated VM '%s'.\n", opts.Name)
	p.Printf("  Verify:    ralph vm doctor --name %s [--provider anthropic|openrouter]\n", opts.Name)
	p.Printf("  Snapshot:  multipass stop %s && multipass snapshot %s --name baseline && multipass start %s\n",
		opts.Name, opts.Name, opts.Name)
	return p.Err()
}

// existingAliasKey returns the key of an existing "Host <name>" entry, or "" without one.
func existingAliasKey(ctx context.Context, configPath, name string) (string, error) {
	config, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read ~/.ssh/config: %w", err)
	}
	if !vm.HasHost(string(config), name) {
		return "", nil
	}
	return vm.IdentityFile(ctx, name)
}

// chooseKey returns the SSH key for the VM: --key, else the key of the existing entry, else a new one.
func chooseKey(ctx context.Context, p *printer.Printer, opts Options, sshDir, aliasKey string) (string, error) {
	if opts.Key != "" {
		key, err := vm.ExpandHome(opts.Key)
		if err != nil {
			return "", err
		}
		if !isFile(key) || !isFile(key+".pub") {
			return "", fmt.Errorf("key not found: %s (needs %s.pub too)", vm.ShortHome(key), vm.ShortHome(key))
		}
		if aliasKey != "" && aliasKey != key {
			return "", fmt.Errorf("'Host %s' in ~/.ssh/config uses %s; pass that key or remove the entry",
				opts.Name, vm.ShortHome(aliasKey))
		}
		return key, nil
	}
	if aliasKey != "" {
		if !isFile(aliasKey) || !isFile(aliasKey+".pub") {
			return "", fmt.Errorf("key of 'Host %s' not found: %s", opts.Name, vm.ShortHome(aliasKey))
		}
		return aliasKey, nil
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return "", fmt.Errorf("create ~/.ssh: %w", err)
	}
	var key string
	for {
		suffix := make([]byte, 2)
		if _, err := rand.Read(suffix); err != nil {
			return "", fmt.Errorf("make a key name: %w", err)
		}
		key = filepath.Join(sshDir, "multipass_"+hex.EncodeToString(suffix))
		if _, err := os.Lstat(key); errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	if _, err := proc.Output(ctx, proc.Options{}, "ssh-keygen", "-q", "-t", "ed25519", "-f", key, "-N", "",
		"-C", "multipass-"+opts.Name); err != nil {
		return "", err
	}
	p.Printf("==> Created key %s\n", vm.ShortHome(key))
	return key, p.Err()
}

// CloudInit puts the public key into the cloud-init template in place of __SSH_PUBKEY__.
func CloudInit(template, publicKey string) (string, error) {
	ci := strings.ReplaceAll(template, "__SSH_PUBKEY__", strings.TrimSpace(publicKey))
	for _, line := range strings.Split(ci, "\n") {
		if strings.HasPrefix(line, "  - ssh-") {
			return ci, nil
		}
	}
	return "", errors.New("could not insert the public key into the cloud-init file")
}

// appendHost appends an entry to the SSH config, creating the file if needed.
func appendHost(path, block string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("write ~/.ssh/config: %w", err)
	}
	_, err = f.WriteString(block)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("write ~/.ssh/config: %w", err)
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
