package syncconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCheckFiles(t *testing.T) {
	tests := []struct {
		name, path, data, err string
	}{
		{name: "plain settings", path: ".claude/settings.json", data: `{"env": {"DISABLE_AUTOUPDATER": "1"}}`},
		{name: "dummy apiKey", path: ".pi/agent/models.json", data: `{"providers": {"a": {"apiKey": "via-proxy"}}}`},
		{name: "not JSON", path: ".bashrc", data: "export X=1"},
		{name: "real apiKey", path: ".pi/agent/models.json", data: `{"providers": {"a": {"apiKey": "abc"}}}`,
			err: `secrets or provider settings in vm/home: .pi/agent/models.json (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "apiKey in a list", path: "x.json", data: `[{"apiKey": null}]`,
			err: `secrets or provider settings in vm/home: x.json (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "base URL", path: ".claude/settings.json", data: `{"env": {"ANTHROPIC_BASE_URL": "http://x"}}`,
			err: `secrets or provider settings in vm/home: .claude/settings.json (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "anthropic key in text", path: ".profile", data: "export K=sk-ant-123",
			err: `secrets or provider settings in vm/home: .profile (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "openrouter key", path: "a.txt", data: "sk-or-v1-x",
			err: `secrets or provider settings in vm/home: a.txt (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "oauth token", path: "a.txt", data: "CLAUDE_CODE_OAUTH_TOKEN=x",
			err: `secrets or provider settings in vm/home: a.txt (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "api key helper", path: "s.json", data: `{"apiKeyHelper": "x"}`,
			err: `secrets or provider settings in vm/home: s.json (only the dummy apiKey "via-proxy" is allowed)`},
		{name: "invalid JSON", path: "s.json", data: `{"a": `, err: "invalid JSON: vm/home/s.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckFiles([]File{{Path: tt.path, Data: []byte(tt.data)}})
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.err {
				t.Fatalf("got %q, want %q", got, tt.err)
			}
		})
	}
	err := CheckFiles([]File{{Path: "a", Data: []byte("sk-ant-")}, {Path: "b", Data: []byte("ok")}, {Path: "c", Data: []byte("sk-or-")}})
	if err == nil || err.Error() != `secrets or provider settings in vm/home: a c (only the dummy apiKey "via-proxy" is allowed)` {
		t.Fatalf("several files: %v", err)
	}
}

func TestReplaceProxy(t *testing.T) {
	in := `{"a": "__PROXY__:4001", "b": "__PROXY__:4002/api/v1", "c": "__proxy__"}`
	want := `{"a": "http://192.168.252.1:4001", "b": "http://192.168.252.1:4002/api/v1", "c": "__proxy__"}`
	if got := string(ReplaceProxy([]byte(in), ProxyURL("192.168.252.1"))); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestReadFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{".pi/agent/models.json", ".claude/settings.json", ".DS_Store", ".claude/.DS_Store"} {
		path := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, err := ReadFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []File{{".claude/settings.json", []byte(".claude/settings.json")}, {".pi/agent/models.json", []byte(".pi/agent/models.json")}}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("got %v", files)
	}

	empty := t.TempDir()
	if _, err := ReadFiles(empty); err == nil || err.Error() != "no files in "+empty {
		t.Fatalf("empty: %v", err)
	}
	if _, err := ReadFiles(filepath.Join(empty, "missing")); err == nil || err.Error() != "no files in "+filepath.Join(empty, "missing") {
		t.Fatalf("missing: %v", err)
	}
}

// The repo's own vm/home passes the check.
func TestRepoFilesPass(t *testing.T) {
	files, err := ReadFiles(filepath.Join("..", "..", "..", "vm", "home"))
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckFiles(files); err != nil {
		t.Fatal(err)
	}
}
