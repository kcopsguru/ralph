package proxy

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	anthropicKey  = "sk-ant-real-key"
	openrouterKey = "sk-or-real-key"
)

// upstream records the last request it got.
type upstream struct {
	srv  *httptest.Server
	mu   sync.Mutex
	req  *http.Request
	body string
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.req, u.body = r, string(body)
		u.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "answer")
	}))
	t.Cleanup(u.srv.Close)
	return u
}

// lineLog is a log the handler writes to from its goroutine; each line is also sent on lines.
type lineLog struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	lines chan string
}

func newLineLog() *lineLog { return &lineLog{lines: make(chan string, 10)} }

func (l *lineLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines <- string(b)
	return l.buf.Write(b)
}

// next waits for the next log line.
func (l *lineLog) next() string { return <-l.lines }

func proxyTo(t *testing.T, provider, key, target string, log io.Writer) *httptest.Server {
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	p := httptest.NewServer(Handler(provider, key, u, log))
	t.Cleanup(p.Close)
	return p
}

func TestHandlerHeaders(t *testing.T) {
	tests := []struct {
		provider, key, path  string
		wantPath             string
		wantAuth, wantAPIKey string
	}{
		{"anthropic", anthropicKey, "/v1/messages", "/v1/messages", "", anthropicKey},
		{"openrouter", openrouterKey, "/api/v1/messages", "/api/v1/messages", "Bearer " + openrouterKey, ""},
		{"openrouter", openrouterKey, "/api/v1/v1/messages", "/api/v1/messages", "Bearer " + openrouterKey, ""},
		{"openrouter", openrouterKey, "/api/v1/chat/completions", "/api/v1/chat/completions", "Bearer " + openrouterKey, ""},
		{"anthropic", anthropicKey, "/api/v1/v1/messages", "/api/v1/v1/messages", "", anthropicKey},
	}
	for _, tt := range tests {
		t.Run(tt.provider+tt.path, func(t *testing.T) {
			up := newUpstream(t)
			log := newLineLog()
			p := proxyTo(t, tt.provider, tt.key, up.srv.URL, log)

			req, err := http.NewRequest(http.MethodPost, p.URL+tt.path+"?beta=true", strings.NewReader(`{"m":1}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer via-proxy")
			req.Header.Set("X-Api-Key", "via-proxy")
			req.Header.Set("Anthropic-Version", "2023-06-01")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusCreated || string(body) != "answer" {
				t.Fatalf("response %d %q", resp.StatusCode, body)
			}

			up.mu.Lock()
			defer up.mu.Unlock()
			got := up.req
			if got.URL.Path != tt.wantPath || got.URL.RawQuery != "beta=true" {
				t.Errorf("path %s?%s, want %s?beta=true", got.URL.Path, got.URL.RawQuery, tt.wantPath)
			}
			if a := got.Header.Get("Authorization"); a != tt.wantAuth {
				t.Errorf("Authorization %q, want %q", a, tt.wantAuth)
			}
			if k := got.Header.Get("X-Api-Key"); k != tt.wantAPIKey {
				t.Errorf("x-api-key %q, want %q", k, tt.wantAPIKey)
			}
			if got.Header.Get("Anthropic-Version") != "2023-06-01" || up.body != `{"m":1}` {
				t.Errorf("other headers or body changed: %v %q", got.Header, up.body)
			}
			if want := strings.TrimPrefix(up.srv.URL, "http://"); got.Host != want {
				t.Errorf("Host %q, want the upstream host %q", got.Host, want)
			}

			line := log.next()
			if !strings.HasPrefix(line, fmt.Sprintf("%s POST %s 201 ", tt.provider, tt.path)) || strings.Count(line, "\n") != 1 {
				t.Errorf("log %q", line)
			}
			for _, secret := range []string{tt.key, "via-proxy", "Bearer", "2023-06-01", "beta"} {
				if strings.Contains(line, secret) {
					t.Errorf("log %q contains %q", line, secret)
				}
			}
		})
	}
}

// A streamed response reaches the client while the upstream is still sending.
func TestHandlerStreams(t *testing.T) {
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "event: one\n")
		_ = http.NewResponseController(w).Flush()
		<-release
		_, _ = io.WriteString(w, "event: two\n")
	}))
	defer up.Close()
	p := proxyTo(t, "anthropic", anthropicKey, up.URL, io.Discard)

	resp, err := http.Get(p.URL + "/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	r := bufio.NewReader(resp.Body)
	first, err := r.ReadString('\n') // blocks forever if the proxy buffered the response
	if err != nil || first != "event: one\n" {
		t.Fatalf("first %q %v", first, err)
	}
	close(release)
	rest, _ := io.ReadAll(r)
	if string(rest) != "event: two\n" {
		t.Fatalf("rest %q", rest)
	}
}

func TestHandlerUpstreamDown(t *testing.T) {
	log := newLineLog()
	p := proxyTo(t, "anthropic", anthropicKey, "http://127.0.0.1:1", log)
	resp, err := http.Get(p.URL + "/v1/messages")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status %d", resp.StatusCode)
	}
	line := log.next()
	if strings.Contains(line, anthropicKey) || !strings.HasPrefix(line, "anthropic GET /v1/messages 502 ") ||
		!strings.Contains(line, "connection refused") || strings.Count(line, "\n") != 1 {
		t.Fatalf("log %q", line)
	}
}

func TestSelectProviders(t *testing.T) {
	both := map[string]string{"RALPH_ANTHROPIC_KEY": "a", "RALPH_OPENROUTER_KEY": "o"}
	onlyOR := map[string]string{"RALPH_OPENROUTER_KEY": "o"}
	tests := []struct {
		name string
		env  map[string]string
		only string
		want string // served names, or the error
	}{
		{"both keys", both, "", "anthropic openrouter"},
		{"one key", onlyOR, "", "openrouter"},
		{"argument", both, "anthropic", "anthropic"},
		{"argument without its key", onlyOR, "anthropic", "RALPH_ANTHROPIC_KEY is not set (read -rs RALPH_ANTHROPIC_KEY && export RALPH_ANTHROPIC_KEY)"},
		{"no key", map[string]string{}, "", "no key set: read -rs RALPH_ANTHROPIC_KEY && export RALPH_ANTHROPIC_KEY (or RALPH_OPENROUTER_KEY)"},
		{"unknown provider", both, "openai", "unknown provider: openai (anthropic or openrouter)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectProviders(Providers(), tt.only, func(k string) string { return tt.env[k] })
			var names []string
			for _, s := range got {
				names = append(names, s.Name)
				if s.key != tt.env[s.KeyVar] {
					t.Errorf("%s key %q", s.Name, s.key)
				}
			}
			result := strings.Join(names, " ")
			if err != nil {
				result = err.Error()
			}
			if result != tt.want {
				t.Fatalf("got %q, want %q", result, tt.want)
			}
		})
	}
}

// readyWriter collects output and closes ready once the proxy says it runs.
type readyWriter struct {
	mu      sync.Mutex
	changed *sync.Cond
	buf     bytes.Buffer
	ready   chan struct{}
	once    sync.Once
}

func newReadyWriter() *readyWriter {
	w := &readyWriter{ready: make(chan struct{})}
	w.changed = sync.NewCond(&w.mu)
	return w
}

func (w *readyWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(b)
	if strings.Contains(w.buf.String(), "Ctrl-C to stop.") {
		w.once.Do(func() { close(w.ready) })
	}
	w.changed.Broadcast()
	return n, err
}

// waitFor waits until the output contains s.
func (w *readyWriter) waitFor(s string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for !strings.Contains(w.buf.String(), s) {
		w.changed.Wait()
	}
}

func (w *readyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func testProviders(t *testing.T) []Provider {
	up := newUpstream(t)
	ps := Providers()
	for i := range ps {
		ps[i].Port = freePort(t)
		ps[i].Upstream = up.srv.URL
	}
	return ps
}

func TestRunListensOnlyServed(t *testing.T) {
	providers := testProviders(t)
	env := map[string]string{"RALPH_ANTHROPIC_KEY": anthropicKey, "RALPH_OPENROUTER_KEY": openrouterKey}
	out := newReadyWriter()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{Only: "openrouter", Getenv: func(k string) string { return env[k] }, Addr: "127.0.0.1", Providers: providers}, out)
	}()
	select {
	case <-out.ready:
	case err := <-done:
		t.Fatalf("Run ended: %v (output %q)", err, out.String())
	}

	anthropic := "127.0.0.1:" + strconv.Itoa(providers[0].Port)
	openrouter := "127.0.0.1:" + strconv.Itoa(providers[1].Port)
	if c, err := net.Dial("tcp", anthropic); err == nil {
		_ = c.Close()
		t.Errorf("anthropic port %s listens without being served", anthropic)
	}
	resp, err := http.Get("http://" + openrouter + "/api/v1/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	out.waitFor("openrouter GET /api/v1/v1/models 201 ")

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
	host := strings.TrimPrefix(providers[1].Upstream, "http://")
	want := fmt.Sprintf("Proxy %s → %s\nCtrl-C to stop.\nopenrouter GET /api/v1/v1/models 201 ", openrouter, host)
	if !strings.HasPrefix(out.String(), want) {
		t.Fatalf("output %q, want it to start with %q", out.String(), want)
	}
	if strings.Contains(out.String(), openrouterKey) || strings.Contains(out.String(), anthropicKey) {
		t.Fatal("key in the output")
	}
}

func TestRunPortInUse(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	providers := testProviders(t)
	providers[1].Port = busy.Addr().(*net.TCPAddr).Port
	env := map[string]string{"RALPH_ANTHROPIC_KEY": anthropicKey, "RALPH_OPENROUTER_KEY": openrouterKey}
	err = Run(context.Background(), Options{Getenv: func(k string) string { return env[k] }, Addr: "127.0.0.1", Providers: providers}, io.Discard)
	want := fmt.Sprintf("port %d is in use on 127.0.0.1 (another ralph vm proxy?)", providers[1].Port)
	if err == nil || err.Error() != want {
		t.Fatalf("error %v, want %s", err, want)
	}
	// the anthropic listener opened before is closed again
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(providers[0].Port))
	if err != nil {
		t.Fatalf("anthropic port still taken: %v", err)
	}
	_ = l.Close()
}

func TestRewritePath(t *testing.T) {
	for in, want := range map[string]string{
		"/api/v1/v1/messages":    "/api/v1/messages",
		"/api/v1/messages":       "/api/v1/messages",
		"/api/v1/v1/":            "/api/v1/",
		"/x/api/v1/v1/messages":  "/x/api/v1/v1/messages",
		"/api/v1/v1/v1/messages": "/api/v1/v1/messages",
	} {
		if got := RewritePath(in); got != want {
			t.Errorf("RewritePath(%s) = %s, want %s", in, got, want)
		}
	}
}
