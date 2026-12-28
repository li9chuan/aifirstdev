package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mholt/acmez/v3/acme"
)

// http01Solver owns a temporary challenge-only listener per provider. Control
// calls serialize local bind/close. Serving a request never takes that lock.
// No account keys, business handlers or global ACME challenge state are shared.
type http01Solver struct {
	provider *acmeProvider
	addr     string
	mu       sync.Mutex
	active   *http01Listener
}

type http01Key struct{ domain, path string }

type http01Listener struct {
	server *http.Server
	port   string
	done   chan error
	mu     sync.RWMutex
	proofs map[http01Key]string // Active DNS name + exact resource path -> key authorization.
}

func (s *http01Solver) Present(ctx context.Context, c acme.Challenge) error {
	key, err := s.key(c)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.provider.ctx.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if l := s.active; l != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		if v, exists := l.proofs[key]; exists && v != c.KeyAuthorization {
			return errors.New("http acme: conflicting HTTP-01 authorization")
		}
		l.proofs[key] = c.KeyAuthorization
		return nil
	}

	// Bind synchronously before telling the CA it may start validating. The
	// address was validated as a local IP literal or wildcard, never a DNS name.
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("http acme: HTTP-01 listen: %w", err)
	}
	_, port, _ := net.SplitHostPort(s.addr)
	l := &http01Listener{port: port, done: make(chan error, 1), proofs: map[http01Key]string{key: c.KeyAuthorization}}
	l.server = &http.Server{
		Handler: l, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8 << 10,
		ErrorLog: log.New(io.Discard, "", 0), DisableGeneralOptionsHandler: true,
	}
	l.server.SetKeepAlivesEnabled(false)
	s.active = l
	go func() { l.done <- l.server.Serve(ln) }()
	return nil
}

func (s *http01Solver) CleanUp(_ context.Context, c acme.Challenge) error {
	// acmez also calls CleanUp on failed Present and with canceled contexts.
	key, err := s.key(c)
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.active
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if l.proofs[key] == c.KeyAuthorization {
		delete(l.proofs, key)
	}
	remaining := len(l.proofs)
	l.mu.Unlock()
	if remaining != 0 {
		return nil
	}
	return s.stopUnsafe()
}

func (s *http01Solver) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopUnsafe()
}

// stopUnsafe requires s.mu. Close also drops incomplete requests. Wait for
// Serve even if shutdown raced its first instruction, before allowing rebind.
func (s *http01Solver) stopUnsafe() error {
	l := s.active
	if l == nil {
		return nil
	}
	s.active = nil
	l.mu.Lock()
	clear(l.proofs)
	l.mu.Unlock()
	err := l.server.Close()
	if serveErr := <-l.done; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}

func (s *http01Solver) key(c acme.Challenge) (http01Key, error) {
	domain, err := normalizeDomain(c.Identifier.Value)
	if err != nil || c.Type != acme.ChallengeTypeHTTP01 || c.Identifier.Type != "dns" || !slices.Contains(s.provider.domains, domain) {
		return http01Key{}, errors.New("http acme: unexpected HTTP-01 identifier")
	}
	suffix, ok := strings.CutPrefix(c.KeyAuthorization, c.Token+".")
	if !ok || !base64URLPart(c.Token) || !base64URLPart(suffix) {
		return http01Key{}, errors.New("http acme: invalid HTTP-01 authorization")
	}
	return http01Key{domain, c.HTTP01ResourcePath()}, nil
}

func base64URLPart(s string) bool {
	if len(s) == 0 || len(s) > 1024 {
		return false
	}
	for _, c := range s {
		switch {
		case '0' <= c && c <= '9', 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}

func (l *http01Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	host := r.Host
	if h, port, err := net.SplitHostPort(host); err == nil {
		if port != "80" && port != l.port {
			http.NotFound(w, r)
			return
		}
		host = h
	}
	name, err := normalizeDomain(host)
	if err != nil || r.Method != http.MethodGet || r.ContentLength != 0 || r.RequestURI != r.URL.Path || r.Header.Get("Upgrade") != "" {
		http.NotFound(w, r)
		return
	}
	l.mu.RLock()
	proof := l.proofs[http01Key{name, r.RequestURI}]
	l.mu.RUnlock()
	if proof == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.WriteString(w, proof)
}

// A configuration conflict must fail before registering an account or ordering.
// This check uses the actual bound TLS address, including ephemeral ports.
func challengeConflicts(addr string, tlsAddr net.Addr) bool {
	tlsTCP, ok := tlsAddr.(*net.TCPAddr)
	if !ok {
		return false
	}
	host, port, _ := net.SplitHostPort(addr)
	if port != strconv.Itoa(tlsTCP.Port) {
		return false
	}
	ip, _ := netip.ParseAddr(host)
	return host == "" || ip.IsUnspecified() || tlsTCP.IP.IsUnspecified() || ip.Unmap() == tlsTCP.AddrPort().Addr().Unmap()
}
