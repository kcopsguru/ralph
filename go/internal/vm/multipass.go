package vm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kcopsguru/ralph/internal/proc"
)

// Instance is a Multipass VM.
type Instance struct {
	Name  string   `json:"name"`
	State string   `json:"state"`
	IPv4  []string `json:"ipv4"`
}

// Running reports whether the VM runs.
func (i Instance) Running() bool { return i.State == "Running" }

// List returns the Multipass VMs (multipass list --format json).
func List(ctx context.Context) ([]Instance, error) {
	out, err := proc.Output(ctx, proc.Options{}, "multipass", "list", "--format", "json")
	if err != nil {
		var procErr *proc.Error
		if errors.As(err, &procErr) && strings.Contains(strings.ToLower(procErr.Stderr), "socket access denied") {
			return nil, errors.New("multipass denied access: run 'sudo multipass set local.passphrase' as an admin, " +
				"then 'multipass authenticate'")
		}
		return nil, err
	}
	return ParseList([]byte(out))
}

// ParseList parses the output of multipass list --format json.
func ParseList(data []byte) ([]Instance, error) {
	var list struct {
		List []Instance `json:"list"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read multipass list: %w", err)
	}
	return list.List, nil
}

// Find returns the VM called name.
func Find(instances []Instance, name string) (Instance, bool) {
	for _, i := range instances {
		if i.Name == name {
			return i, true
		}
	}
	return Instance{}, false
}
