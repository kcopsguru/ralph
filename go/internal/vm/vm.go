// Package vm reaches the Ralph VMs: Multipass state, SSH, scripts run in a VM, rsync, the SSH config entry and
// the host's address on the Multipass network.
package vm

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/kcopsguru/ralph/internal/proc"
)

var validName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*$`)

// CheckName returns an error for a name Multipass or an SSH alias can't use.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid name: %s (letters, digits and -, starting with a letter)", name)
	}
	if name == "primary" {
		return fmt.Errorf("the name 'primary' is reserved by Multipass")
	}
	return nil
}

// SSHOptions are the options of every ssh call to a VM: no prompts, a short connect timeout, a new host key
// accepted.
func SSHOptions() []string {
	return []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "StrictHostKeyChecking=accept-new"}
}

// remoteArgs are the ssh arguments that run script in a login shell (Nix on PATH) in the VM.
func remoteArgs(name, script string) []string {
	return append(SSHOptions(), name, "bash -lc "+proc.ShQuote(script))
}

// Run runs script in the VM and returns its output. Its error output becomes part of the error.
func Run(ctx context.Context, name, script string) (string, error) {
	return proc.Output(ctx, proc.Options{}, "ssh", remoteArgs(name, script)...)
}

// CombinedOutput runs script in the VM and returns its output and error output.
func CombinedOutput(ctx context.Context, name, script string) (string, error) {
	return proc.CombinedOutput(ctx, proc.Options{}, "ssh", remoteArgs(name, script)...)
}

// Rsync copies the contents of the local folder src into dst (relative to the home folder) in the VM, keeping
// modification times.
func Rsync(ctx context.Context, src, name, dst string) error {
	ssh := "ssh " + strings.Join(SSHOptions(), " ")
	_, err := proc.Output(ctx, proc.Options{}, "rsync", "-rt", "-e", ssh, strings.TrimSuffix(src, "/")+"/", name+":"+dst)
	return err
}

// Gateway returns the VM's default gateway: the host's address on the Multipass network, where ralph vm proxy
// listens.
func Gateway(ctx context.Context, name string) (string, error) {
	gw, err := Run(ctx, name, `ip -4 route show default | awk '{print $3; exit}'`)
	return strings.TrimSpace(gw), err
}

// CloseSSH closes a shared SSH connection to the VM, if there is one.
func CloseSSH(ctx context.Context, name string) {
	_, _ = proc.Output(ctx, proc.Options{}, "ssh", "-O", "exit", name) // no shared connection is fine
}
