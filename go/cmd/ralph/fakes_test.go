package main

// Fakes of the commands ralph runs, installed on PATH by testscript.Main:
//
//	multipass  VMs in $FAKE_VM_STATE, one per line: "<name> <state> [<ipv4>...]"; launch adds
//	           "<name> Running 127.0.0.2" (and copies the cloud-init file to $FAKE_VM_STATE.cloud-init),
//	           delete removes the line. FAKE_MULTIPASS_DENIED=1: socket access denied; FAKE_LAUNCH_FAIL=1:
//	           launch fails without creating the VM.
//	ssh        -G <host>: the IdentityFile of "Host <host>" in $HOME/.ssh/config; -O exit: nothing; else runs
//	           the command with bash in the fake VM (HOME=$FAKE_VM_HOME, $FAKE_VM_BIN first on PATH; "bash -lc"
//	           runs as "bash -c", as a login shell would reorder PATH on macOS). The VM must be Running.
//	rsync      -rt -e <ssh> <src>/ <host>:<dst>: copies into $FAKE_VM_HOME/<dst>.
//
// Every call is appended to $FAKE_LOG. In the fake VM, ip prints the gateway 127.0.0.1, uname -m prints
// aarch64, and curl succeeds for the ports in $FAKE_PROXY_UP.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rogpeppe/go-internal/testscript"
)

func fakeCommands() map[string]func() {
	return map[string]func(){
		"ralph":     func() { os.Exit(run()) },
		"multipass": func() { os.Exit(fakeMultipass(os.Args[1:])) },
		"ssh":       func() { os.Exit(fakeSSH(os.Args[1:])) },
		"rsync":     func() { os.Exit(fakeRsync(os.Args[1:])) },
	}
}

// setupFakes sets the environment of the fakes and writes the fake VM's base commands.
func setupFakes(env *testscript.Env) error {
	work := env.WorkDir
	vars := map[string]string{
		"HOME":          filepath.Join(work, "home"),
		"FAKE_VM_STATE": filepath.Join(work, "fake", "vms"),
		"FAKE_VM_HOME":  filepath.Join(work, "vmhome"),
		"FAKE_VM_BIN":   filepath.Join(work, "vmbin"),
		"FAKE_LOG":      filepath.Join(work, "fake", "log"),
	}
	for k, v := range vars {
		env.Setenv(k, v)
	}
	for _, dir := range []string{vars["HOME"], vars["FAKE_VM_HOME"], vars["FAKE_VM_BIN"], filepath.Join(work, "fake", "base")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	base := map[string]string{
		"ip":    `echo "default via 127.0.0.1 dev enp0s1 proto dhcp src 127.0.0.2 metric 100"`,
		"uname": `if [ "$1" = -m ]; then echo aarch64; else /usr/bin/uname "$@"; fi`,
		"curl": `for a in "$@"; do case "$a" in http://*) port="${a##*:}"; port="${port%%/*}" ;; esac; done
case " $FAKE_PROXY_UP " in *" $port "*) exit 0 ;; esac
exit 7`,
	}
	for name, body := range base {
		if err := writeScript(filepath.Join(work, "fake", "base", name), body); err != nil {
			return err
		}
	}
	return os.WriteFile(vars["FAKE_VM_STATE"], nil, 0o644)
}

// fakeVMTools is the testscript command fake-vm-tools: stubs of the tools ralph vm doctor checks, all passing.
func fakeVMTools(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: fake-vm-tools")
	}
	tools := map[string]string{
		"cloud-init": `echo "status: done"`,
		"swapon":     `echo "/swapfile 4G"`,
		"sysctl": `case "$2" in
  fs.inotify.max_user_instances) echo 1024 ;;
  fs.inotify.max_user_watches) echo 524288 ;;
  *) echo 0 ;;
esac`,
		"git":    `echo "git version 2.50.1"`,
		"tmux":   `echo "tmux 3.5a"`,
		"node":   `echo v24.1.0`,
		"pi":     `case "$*" in *-p*) echo OK ;; *) echo 0.70.0 ;; esac`,
		"claude": `case "$*" in *-p*) echo "env: $ANTHROPIC_BASE_URL"; echo OK ;; *) echo "2.1.0 (Claude Code)" ;; esac`,
		"devenv": `echo "devenv 2.4.0"`,
		"nix":    `echo "Store URL: daemon"; echo "Trusted: 1"`,
		"docker": `echo "server 28.1.0"`,
		"k3d":    `echo "k3d version v5.8.3"`,
		"agent-browser": `case "$1" in
  doctor) echo "Summary: 12 passed" ;;
  get) echo "Example Domain" ;;
  --version) echo "agent-browser 0.20.0" ;;
esac`,
	}
	dir := ts.Getenv("FAKE_VM_BIN")
	for name, body := range tools {
		ts.Check(writeScript(filepath.Join(dir, name), body))
	}
}

func writeScript(path, body string) error {
	return os.WriteFile(path, []byte("#!/bin/bash\n"+body+"\n"), 0o755)
}

func logCall(name string, args []string) {
	f, err := os.OpenFile(os.Getenv("FAKE_LOG"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintln(f, name, strings.Join(args, " "))
}

type fakeVM struct {
	name, state string
	ips         []string
}

func readVMs() []fakeVM {
	data, _ := os.ReadFile(os.Getenv("FAKE_VM_STATE"))
	var vms []fakeVM
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			vms = append(vms, fakeVM{name: f[0], state: f[1], ips: f[2:]})
		}
	}
	return vms
}

func writeVMs(vms []fakeVM) error {
	var b strings.Builder
	for _, v := range vms {
		fmt.Fprintln(&b, strings.Join(append([]string{v.name, v.state}, v.ips...), " "))
	}
	return os.WriteFile(os.Getenv("FAKE_VM_STATE"), []byte(b.String()), 0o644)
}

func running(name string) bool {
	for _, v := range readVMs() {
		if v.name == name && v.state == "Running" {
			return true
		}
	}
	return false
}

func fakeMultipass(args []string) int {
	logCall("multipass", args)
	if os.Getenv("FAKE_MULTIPASS_DENIED") != "" {
		fmt.Fprintln(os.Stderr, "list failed: cannot connect to the multipass socket\nPlease ensure multipassd is running and '/var/run/multipass_socket' is accessible: socket access denied")
		return 2
	}
	if len(args) == 0 {
		return 2
	}
	vms := readVMs()
	switch args[0] {
	case "list":
		var items []string
		for _, v := range vms {
			ips := make([]string, len(v.ips))
			for i, ip := range v.ips {
				ips[i] = fmt.Sprintf("%q", ip)
			}
			items = append(items, fmt.Sprintf(`{"ipv4":[%s],"name":%q,"release":"26.04","state":%q}`, strings.Join(ips, ","), v.name, v.state))
		}
		fmt.Printf(`{"list":[%s]}`+"\n", strings.Join(items, ","))
	case "launch":
		var name, cloudInit string
		for i := 1; i+1 < len(args); i++ {
			switch args[i] {
			case "--name":
				name = args[i+1]
			case "--cloud-init":
				cloudInit = args[i+1]
			}
		}
		if data, err := os.ReadFile(cloudInit); err == nil {
			_ = os.WriteFile(os.Getenv("FAKE_VM_STATE")+".cloud-init", data, 0o644)
		}
		if os.Getenv("FAKE_LAUNCH_FAIL") != "" {
			fmt.Fprintln(os.Stderr, "launch failed: image not found")
			return 2
		}
		if err := writeVMs(append(vms, fakeVM{name: name, state: "Running", ips: []string{"127.0.0.2"}})); err != nil {
			return 2
		}
		fmt.Println("Launched: " + name)
	case "delete":
		name := args[len(args)-1]
		var kept []fakeVM
		for _, v := range vms {
			if v.name != name {
				kept = append(kept, v)
			}
		}
		if err := writeVMs(kept); err != nil {
			return 2
		}
	default:
		fmt.Fprintln(os.Stderr, "fake multipass: unknown command "+args[0])
		return 2
	}
	return 0
}

func fakeSSH(args []string) int {
	logCall("ssh", args)
	var rest []string
	identity := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o":
			i++
		case "-O":
			return 0
		case "-G":
			identity = true
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) == 0 {
		return 255
	}
	host := rest[0]
	if identity {
		fmt.Println("identityfile " + configIdentity(host))
		return 0
	}
	if !running(host) {
		fmt.Fprintf(os.Stderr, "ssh: connect to host %s port 22: Operation timed out\n", host)
		return 255
	}
	command := strings.Join(rest[1:], " ")
	command = strings.Replace(command, "bash -lc ", "bash -c ", 1)
	vmHome := os.Getenv("FAKE_VM_HOME")
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = vmHome
	cmd.Env = append(os.Environ(),
		"HOME="+vmHome,
		"PATH="+os.Getenv("FAKE_VM_BIN")+":"+filepath.Join(filepath.Dir(os.Getenv("FAKE_LOG")), "base")+":"+os.Getenv("PATH"))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		return 255
	}
	return 0
}

// configIdentity returns the IdentityFile of "Host <host>" in ~/.ssh/config, else ssh's default.
func configIdentity(host string) string {
	f, err := os.Open(filepath.Join(os.Getenv("HOME"), ".ssh", "config"))
	if err == nil {
		defer func() { _ = f.Close() }()
		in := false
		s := bufio.NewScanner(f)
		for s.Scan() {
			fields := strings.Fields(s.Text())
			if len(fields) == 2 && fields[0] == "Host" {
				in = fields[1] == host
			} else if in && len(fields) == 2 && fields[0] == "IdentityFile" {
				return fields[1]
			}
		}
	}
	return "~/.ssh/id_ed25519"
}

func fakeRsync(args []string) int {
	logCall("rsync", args)
	if len(args) < 2 {
		return 1
	}
	src, dst := args[len(args)-2], args[len(args)-1]
	host, path, ok := strings.Cut(dst, ":")
	if !ok || !running(host) {
		fmt.Fprintf(os.Stderr, "ssh: connect to host %s port 22: Operation timed out\nrsync error: unexplained error (code 255)\n", host)
		return 255
	}
	target := filepath.Join(os.Getenv("FAKE_VM_HOME"), path)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return 1
	}
	if out, err := exec.Command("cp", "-R", strings.TrimSuffix(src, "/")+"/.", target).CombinedOutput(); err != nil {
		fmt.Fprint(os.Stderr, string(out))
		return 1
	}
	return 0
}
