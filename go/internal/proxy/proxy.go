// Package proxy is the API-key proxy for the Ralph VMs (ralph vm proxy): it listens on the host's address in the
// Multipass network and forwards each request to the provider's API with the real key, which the VMs never see.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/vm"
)

// Provider is an API the proxy can serve.
type Provider struct {
	// Name is anthropic or openrouter.
	Name string
	// KeyVar is the environment variable with the real key.
	KeyVar string
	// Upstream is the API's base URL.
	Upstream string
	// Port is where the proxy listens for this provider (0 = any free port).
	Port int
}

// Providers returns the providers ralph vm proxy serves.
func Providers() []Provider {
	return []Provider{
		{Name: "anthropic", KeyVar: "RALPH_ANTHROPIC_KEY", Upstream: "https://api.anthropic.com", Port: 4001},
		{Name: "openrouter", KeyVar: "RALPH_OPENROUTER_KEY", Upstream: "https://openrouter.ai", Port: 4002},
	}
}

// Options are the arguments of ralph vm proxy.
type Options struct {
	// Only serves just this provider; empty = every provider whose key is set.
	Only string
	// Getenv reads the keys (os.Getenv).
	Getenv func(string) string
	// Addr is the address to listen on; empty = the host's address on the Multipass network.
	Addr string
	// Providers overrides Providers() (tests).
	Providers []Provider
}

// served is a provider to serve, with its key.
type served struct {
	Provider
	key string
}

// Run serves the providers until ctx is done.
func Run(ctx context.Context, opts Options, out io.Writer) error {
	providers := opts.Providers
	if providers == nil {
		providers = Providers()
	}
	toServe, err := selectProviders(providers, opts.Only, opts.Getenv)
	if err != nil {
		return err
	}
	addr := opts.Addr
	if addr == "" {
		if addr, err = detectAddr(ctx); err != nil {
			return err
		}
	}

	var listeners []net.Listener
	closeAll := func() {
		for _, l := range listeners {
			_ = l.Close() // already closed by the server is fine
		}
	}
	var lc net.ListenConfig
	for _, s := range toServe {
		l, err := lc.Listen(ctx, "tcp", net.JoinHostPort(addr, strconv.Itoa(s.Port)))
		if err != nil {
			closeAll()
			if errors.Is(err, syscall.EADDRINUSE) {
				return fmt.Errorf("port %d is in use on %s (another ralph vm proxy?)", s.Port, addr)
			}
			return fmt.Errorf("listen on %s:%d: %w", addr, s.Port, err)
		}
		listeners = append(listeners, l)
	}

	log := &lockedWriter{w: out}
	p := printer.New(log)
	servers := make([]*http.Server, len(toServe))
	for i, s := range toServe {
		upstream, err := url.Parse(s.Upstream)
		if err != nil {
			closeAll()
			return fmt.Errorf("upstream of %s: %w", s.Name, err)
		}
		servers[i] = &http.Server{
			Handler:           Handler(s.Name, s.key, upstream, log),
			ReadHeaderTimeout: 30 * time.Second,
		}
		p.Printf("Proxy %s → %s\n", listeners[i].Addr(), upstream.Host)
	}
	p.Println("Ctrl-C to stop.")
	if err := p.Err(); err != nil {
		closeAll()
		return err
	}

	errs := make(chan error, len(servers))
	for i, srv := range servers {
		go func() { errs <- srv.Serve(listeners[i]) }()
	}
	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errs:
	}
	for _, srv := range servers {
		_ = srv.Close() // stopping; the streams to the VMs end here
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return nil
}

// selectProviders returns the providers to serve: those whose key is set, or only the one named only.
func selectProviders(providers []Provider, only string, getenv func(string) string) ([]served, error) {
	var result []served
	for _, p := range providers {
		if only != "" && p.Name != only {
			continue
		}
		key := getenv(p.KeyVar)
		if key == "" {
			if only != "" {
				return nil, fmt.Errorf("%s is not set (read -rs %s && export %s)", p.KeyVar, p.KeyVar, p.KeyVar)
			}
			continue
		}
		result = append(result, served{Provider: p, key: key})
	}
	if only != "" && len(result) == 0 {
		return nil, fmt.Errorf("unknown provider: %s (anthropic or openrouter)", only)
	}
	if len(result) == 0 {
		return nil, errors.New("no key set: read -rs RALPH_ANTHROPIC_KEY && export RALPH_ANTHROPIC_KEY (or RALPH_OPENROUTER_KEY)")
	}
	return result, nil
}

// detectAddr returns the host's address on the Multipass network: the host address in the /24 of a running VM.
// It exists only while a VM runs.
func detectAddr(ctx context.Context) (string, error) {
	instances, err := vm.List(ctx)
	if err != nil {
		return "", err
	}
	hostIPs, err := vm.HostIPs()
	if err != nil {
		return "", err
	}
	for _, i := range instances {
		if !i.Running() {
			continue
		}
		if addr, _, ok := vm.HostAddr(i.IPv4, hostIPs); ok {
			return addr, nil
		}
	}
	return "", errors.New("no running VM; start one first")
}

// Handler forwards requests to upstream with the real key and logs one line per request (never headers).
func Handler(provider, key string, upstream *url.URL, log io.Writer) http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			if provider == "openrouter" {
				// Pi's baseUrl (.../api/v1) also applies to its anthropic/* OpenRouter models, which use the
				// Anthropic SDK and append /v1/messages
				r.Out.URL.Path = RewritePath(r.Out.URL.Path)
				r.Out.URL.RawPath = ""
			}
			r.SetURL(upstream) // also sets Host to the upstream host
			SetKey(r.Out.Header, provider, key)
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if rec, ok := w.(*statusRecorder); ok {
				rec.err = err
			}
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		rp.ServeHTTP(rec, r)
		line := fmt.Sprintf("%s %s %s %d %s", provider, r.Method, r.URL.Path, rec.status,
			time.Since(start).Round(time.Millisecond))
		if rec.err != nil {
			line += fmt.Sprintf(" (%v)", rec.err)
		}
		_, _ = fmt.Fprintln(log, line)
	})
}

// SetKey replaces the dummy credentials of a request with the provider's real key.
func SetKey(h http.Header, provider, key string) {
	switch provider {
	case "anthropic":
		h.Del("Authorization")
		h.Set("X-Api-Key", key)
	case "openrouter":
		h.Del("X-Api-Key")
		h.Set("Authorization", "Bearer "+key)
	}
}

// RewritePath turns OpenRouter paths with a doubled version (/api/v1/v1/...) into the real ones (/api/v1/...).
func RewritePath(path string) string {
	if rest, ok := strings.CutPrefix(path, "/api/v1/v1/"); ok {
		return "/api/v1/" + rest
	}
	return path
}

// statusRecorder remembers the response status and a proxy error; Unwrap lets the proxy flush the response
// underneath.
type statusRecorder struct {
	http.ResponseWriter
	status int
	err    error
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// lockedWriter serializes the log lines of concurrent requests.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(b)
}
