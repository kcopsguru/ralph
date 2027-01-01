package vm

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	tests := []struct{ name, err string }{
		{"ralph", ""},
		{"ralph-2", ""},
		{"R2d2", ""},
		{"2ralph", "invalid name: 2ralph (letters, digits and -, starting with a letter)"},
		{"ral_ph", "invalid name: ral_ph (letters, digits and -, starting with a letter)"},
		{"", "invalid name:  (letters, digits and -, starting with a letter)"},
		{"a;b", "invalid name: a;b (letters, digits and -, starting with a letter)"},
		{"primary", "the name 'primary' is reserved by Multipass"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckName(tt.name)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.err {
				t.Fatalf("got %q, want %q", got, tt.err)
			}
		})
	}
}

func TestParseList(t *testing.T) {
	data := `{"list":[{"ipv4":["192.168.252.3","10.1.0.1"],"name":"ralph","release":"26.04","state":"Running"},
	{"ipv4":[],"name":"old","release":"","state":"Stopped"}]}`
	got, err := ParseList([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := []Instance{
		{Name: "ralph", State: "Running", IPv4: []string{"192.168.252.3", "10.1.0.1"}},
		{Name: "old", State: "Stopped", IPv4: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if i, ok := Find(got, "old"); !ok || i.Running() {
		t.Fatalf("Find old: %+v %v", i, ok)
	}
	if _, ok := Find(got, "none"); ok {
		t.Fatal("found none")
	}
	if _, err := ParseList([]byte("multipass error")); err == nil {
		t.Fatal("no error for bad JSON")
	}
}

func TestHostAddr(t *testing.T) {
	host := []string{"127.0.0.1", "10.0.0.5", "192.168.252.1"}
	tests := []struct {
		name         string
		vmIPs        []string
		addr, prefix string
		ok           bool
	}{
		{"bridge", []string{"192.168.252.3"}, "192.168.252.1", "192.168.252.", true},
		{"second VM address", []string{"172.17.0.1", "192.168.252.3"}, "192.168.252.1", "192.168.252.", true},
		{"no match", []string{"192.168.64.2"}, "", "", false},
		{"no address", nil, "", "", false},
		{"not IPv4", []string{"fe80::1", "junk"}, "", "", false},
		{"same /16 only", []string{"10.0.1.5"}, "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, prefix, ok := HostAddr(tt.vmIPs, host)
			if addr != tt.addr || prefix != tt.prefix || ok != tt.ok {
				t.Fatalf("got %q %q %v", addr, prefix, ok)
			}
		})
	}
	if !HostHasIP("10.0.0.5", host) || HostHasIP("10.0.0.6", host) {
		t.Fatal("HostHasIP")
	}
}

func TestHostIPsHasLoopback(t *testing.T) {
	ips, err := HostIPs()
	if err != nil {
		t.Fatal(err)
	}
	if !HostHasIP("127.0.0.1", ips) {
		t.Fatalf("no 127.0.0.1 in %v", ips)
	}
}

func TestHasHost(t *testing.T) {
	config := "Host other\n  User x\nHost ralph\n  User ubuntu\n#Host demo\nHost ralph-2\n"
	for name, want := range map[string]bool{"ralph": true, "other": true, "ralph-2": true, "demo": false, "ral": false} {
		if got := HasHost(config, name); got != want {
			t.Errorf("HasHost(%s) = %v", name, got)
		}
	}
}

func TestHostBlock(t *testing.T) {
	got := HostBlock("ralph", "/home/u/.ssh/multipass_ab12", "192.168.252.")
	want := `
Host ralph
  User ubuntu
  IdentityFile /home/u/.ssh/multipass_ab12
  IdentitiesOnly yes
  ProxyCommand nc $(multipass list --format json | jq -r '.list[] | select(.name == "%n") | .ipv4[] | select(startswith("192.168.252."))' | head -n1) %p
  ControlMaster auto
  ControlPath ~/.ssh/cm-%r@%h:%p
  ControlPersist 10m
`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRemoveHost(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{
			name: "last entry with blank line before",
			in:   "Host a\n  User x\n\nHost ralph\n  User ubuntu\n  ControlPersist 10m\n",
			want: "Host a\n  User x\n",
		},
		{
			name: "middle entry",
			in:   "Host a\n  User x\n\nHost ralph\n  User ubuntu\n\nHost b\n  User y\n",
			want: "Host a\n  User x\n\nHost b\n  User y\n",
		},
		{
			name: "until Match",
			in:   "Host ralph\n  User ubuntu\nMatch host x\n  User z\n",
			want: "Match host x\n  User z\n",
		},
		{
			name: "similar names stay",
			in:   "Host ralph-2\n  User a\n\nHost ralph\n  User b\n\nHost ralph2\n  User c\n",
			want: "Host ralph-2\n  User a\n\nHost ralph2\n  User c\n",
		},
		{
			name: "only entry",
			in:   "\nHost ralph\n  User ubuntu\n",
			want: "",
		},
		{
			name: "absent",
			in:   "Host a\n  User x\n",
			want: "Host a\n  User x\n",
		},
		{
			name: "no final newline",
			in:   "Host a\n  User x\n\nHost ralph\n  User b",
			want: "Host a\n  User x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RemoveHost(tt.in, "ralph"); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHomePaths(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	if got, _ := ExpandHome("~/.ssh/k"); got != "/home/u/.ssh/k" {
		t.Errorf("ExpandHome: %s", got)
	}
	if got, _ := ExpandHome("/abs/~/k"); got != "/abs/~/k" {
		t.Errorf("ExpandHome: %s", got)
	}
	for in, want := range map[string]string{"/home/u/.ssh/k": "~/.ssh/k", "/home/u": "~", "/home/uu/k": "/home/uu/k", "/x": "/x"} {
		if got := ShortHome(in); got != want {
			t.Errorf("ShortHome(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestRemoteArgsQuote(t *testing.T) {
	args := remoteArgs("ralph", `echo "it's $HOME"`)
	if got := strings.Join(args[len(args)-2:], " "); got != `ralph bash -lc 'echo "it'\''s $HOME"'` {
		t.Fatalf("got %s", got)
	}
}
