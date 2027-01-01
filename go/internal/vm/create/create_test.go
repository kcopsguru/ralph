package create

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloudInit(t *testing.T) {
	template := "#cloud-config\nssh_authorized_keys:\n  - __SSH_PUBKEY__\n\npackages: [git]\n"
	got, err := CloudInit(template, "ssh-ed25519 AAAAC3 multipass-ralph\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != "#cloud-config\nssh_authorized_keys:\n  - ssh-ed25519 AAAAC3 multipass-ralph\n\npackages: [git]\n" {
		t.Fatalf("got %q", got)
	}
	if _, err := CloudInit("#cloud-config\n", "ssh-ed25519 AAAA"); err == nil {
		t.Fatal("no error without the placeholder")
	}
	if _, err := CloudInit(template, "not a key"); err == nil {
		t.Fatal("no error for a file that is not a public key")
	}
}

// The repo's cloud-init file has the placeholder where a key belongs.
func TestRepoCloudInit(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "vm", "cloud-init.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := CloudInit(string(data), "ssh-ed25519 AAAA test")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "__SSH_PUBKEY__") {
		t.Fatal("placeholder left")
	}
}
