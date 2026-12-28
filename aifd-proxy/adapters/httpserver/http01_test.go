package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mholt/acmez/v3/acme"
)

func TestHTTP01Config(t *testing.T) {
	valid := TLSConfig{Mode: ModeACME, Domains: []string{testDomain}, CacheDir: "certs", AgreeTerms: true, ACMEChallenge: ChallengeHTTP01}
	for _, addr := range []string{"", "127.0.0.1:5002", "[::1]:5002", ":80"} {
		cfg := valid
		cfg.HTTPChallengeAddr = addr
		got, err := normalizeConfig(cfg)
		if addr == "" {
			addr = ":80"
		}
		if err != nil || got.HTTPChallengeAddr != addr || got.ACMEChallenge != ChallengeHTTP01 {
			t.Fatalf("normalization = %+v, %v", got, err)
		}
	}
	for _, addr := range []string{"localhost:80", "http://:80", "80", ":0", ":http", ":-1", ":65536", "127.0.0.1", "127.0.0.1:80/"} {
		cfg := valid
		cfg.HTTPChallengeAddr = addr
		if cfg.Validate() == nil {
			t.Errorf("accepted invalid challenge addr %q", addr)
		}
	}
	for _, challenge := range []ACMEChallenge{"", ChallengeTLSALPN01, "dns-01"} {
		cfg := valid
		cfg.ACMEChallenge, cfg.HTTPChallengeAddr = challenge, ":80"
		if cfg.Validate() == nil {
			t.Errorf("accepted HTTP listener for %q", challenge)
		}
	}
	for _, cfg := range []TLSConfig{
		{ACMEChallenge: ChallengeHTTP01},
		{HTTPChallengeAddr: ":80"},
		{Mode: ModeManual, Domains: []string{testDomain}, CertFile: "c", KeyFile: "k", ACMEChallenge: ChallengeHTTP01},
	} {
		if cfg.Validate() == nil {
			t.Error("accepted challenge settings without ACME")
		}
	}
}

func checkHTTP01Released(t *testing.T, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("HTTP-01 listener still bound: %v", err)
	}
	_ = ln.Close()
}

func testHTTP01Challenge(domain, token string) acme.Challenge {
	return acme.Challenge{
		Type: acme.ChallengeTypeHTTP01, Identifier: acme.Identifier{Type: "dns", Value: domain},
		Token: token, KeyAuthorization: token + ".test_thumbprint",
	}
}

func testHTTP01Provider(t *testing.T) *acmeProvider {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := TLSConfig{Mode: ModeACME, Domains: []string{testDomain, "other.example.test"},
		CacheDir: t.TempDir(), AgreeTerms: true, ACMEEnvironment: "staging",
		ACMEChallenge: ChallengeHTTP01, HTTPChallengeAddr: ln.Addr().String()}
	// Constructing the provider never binds the HTTP port or contacts a CA.
	p, err := newACMEProvider(t.Context(), cfg, nil, func(string) {}, acmeOptions{})
	_ = ln.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	solvers := p.issuer.client.ChallengeSolvers
	if p.http01 == nil || len(solvers) != 1 || solvers[acme.ChallengeTypeHTTP01] != p.http01 ||
		slices.Contains(p.TLSConfig().NextProtos, "acme-tls/1") {
		t.Fatal("HTTP-01 must not select or advertise TLS-ALPN")
	}
	return p
}

func TestHTTP01IsolationAndLifetime(t *testing.T) {
	s := testHTTP01Provider(t).http01
	first := testHTTP01Challenge(testDomain, "first_token")
	second := testHTTP01Challenge("other.example.test", "another-token")
	for _, bad := range []acme.Challenge{
		testHTTP01Challenge("unknown.example.test", "token"),
		testHTTP01Challenge(testDomain, "../bad"),
		testHTTP01Challenge(testDomain, ""),
	} {
		if err := s.Present(t.Context(), bad); err == nil {
			t.Fatal("invalid HTTP challenge accepted")
		}
	}
	checkHTTP01Released(t, s.addr)
	for _, c := range []acme.Challenge{first, second} {
		if err := s.Present(t.Context(), c); err != nil {
			t.Fatal(err)
		}
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	get := func(method, host, path, want string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+s.addr+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("unexpected HTTP-01 response", err)
		}
		if want == "" {
			if resp.StatusCode != http.StatusNotFound || strings.Contains(string(body), "thumbprint") {
				t.Errorf("unexpected response to %s %s %s", method, host, path)
			}
		} else if resp.StatusCode != 200 || string(body) != want {
			t.Errorf("wrong proof for %s %s", host, path)
		}
	}
	path := first.HTTP01ResourcePath()
	get("GET", testDomain, path, first.KeyAuthorization)
	get("GET", "API.EXAMPLE.TEST:80", path, first.KeyAuthorization)
	get("GET", "api.example.test:443", path, "")
	get("GET", second.Identifier.Value, path, "")
	get("GET", "unknown.example.test", path, "")
	get("GET", testDomain, path+"?", "")
	get("GET", testDomain, path+"?test=1", "")
	get("GET", testDomain, strings.Replace(path, "_", "%5f", 1), "")
	get("GET", testDomain, "/api/private", "")
	get("POST", testDomain, path, "")
	other := first
	other.KeyAuthorization = first.Token + ".other"
	if err := s.Present(t.Context(), other); err == nil {
		t.Fatal("authorization overwritten")
	}
	if err := s.CleanUp(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	get("GET", testDomain, path, first.KeyAuthorization)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for range 2 {
		if err := s.CleanUp(canceled, first); err != nil {
			t.Fatal(err)
		}
	}
	get("GET", testDomain, path, "")
	get("GET", second.Identifier.Value, second.HTTP01ResourcePath(), second.KeyAuthorization)
	if err := s.CleanUp(canceled, second); err != nil {
		t.Fatal(err)
	}
	checkHTTP01Released(t, s.addr)
}

func TestHTTP01BusyPortAndProviderShutdown(t *testing.T) {
	p := testHTTP01Provider(t)
	s := p.http01
	c := testHTTP01Challenge(testDomain, "sample")
	busy, err := net.Listen("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	if err := s.Present(t.Context(), c); err == nil {
		t.Fatal("busy HTTP-01 port must fail without falling back to TLS-ALPN")
	}
	_ = s.CleanUp(t.Context(), c)
	if err := busy.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Present(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", s.addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = io.WriteString(conn, "GET /")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := p.Close(ctx); err != nil {
		t.Fatal(err)
	}
	checkHTTP01Released(t, s.addr)
	if err := s.Present(t.Context(), c); !errors.Is(err, context.Canceled) {
		t.Fatal("challenge revived after shutdown", err)
	}
}

func TestHTTP01ConcurrentOrders(t *testing.T) {
	s := testHTTP01Provider(t).http01
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			c := testHTTP01Challenge(testDomain, fmt.Sprintf("token%d", i))
			if err := s.Present(t.Context(), c); err != nil {
				t.Error(err)
				return
			}
			if err := s.CleanUp(t.Context(), c); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	checkHTTP01Released(t, s.addr)
}

func TestHTTP01RejectsHTTPSListenerCollision(t *testing.T) {
	cache := t.TempDir()
	cfg := TLSConfig{Mode: ModeACME, Domains: []string{testDomain}, AgreeTerms: true, CacheDir: cache, ACMEChallenge: ChallengeHTTP01}
	for _, addr := range []string{":5002", "127.0.0.1:5002"} {
		cfg.HTTPChallengeAddr = addr
		if p, err := newACMEProvider(t.Context(), cfg, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5002}, func(string) {}, acmeOptions{}); err == nil {
			_ = p.Close(t.Context())
			t.Fatalf("accepted overlapping listeners %s", addr)
		}
	}
}
