package feeds

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSafeHTTPClientBlocksSSRFAndRedirects(t *testing.T) {
	t.Run("blocks IPv4 loopback", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		client := NewSafeHTTPClient(2*time.Second, false)
		defer client.CloseIdleConnections()

		res, err := client.Get(srv.URL)
		if res != nil {
			res.Body.Close()
		}
		if err == nil {
			t.Fatalf("GET %s succeeded, want a blocked error", srv.URL)
		}
		if !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("GET %s error = %v, want an error containing %q", srv.URL, err, "blocked")
		}
	})

	t.Run("blocks IPv6 loopback", func(t *testing.T) {
		ln, err := net.Listen("tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("IPv6 loopback is unavailable: %v", err)
		}
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		srv.Listener.Close()
		srv.Listener = ln
		srv.Start()
		defer srv.Close()

		client := NewSafeHTTPClient(2*time.Second, false)
		defer client.CloseIdleConnections()

		res, err := client.Get(srv.URL)
		if res != nil {
			res.Body.Close()
		}
		if err == nil {
			t.Fatalf("GET %s succeeded, want a blocked error", srv.URL)
		}
		if !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("GET %s error = %v, want an error containing %q", srv.URL, err, "blocked")
		}
	})

	t.Run("blocks cloud metadata address", func(t *testing.T) {
		client := NewSafeHTTPClient(2*time.Second, false)
		defer client.CloseIdleConnections()

		res, err := client.Get("http://169.254.169.254/")
		if res != nil {
			res.Body.Close()
		}
		if err == nil {
			t.Fatal("GET http://169.254.169.254/ succeeded, want a blocked error")
		}
		if !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("GET http://169.254.169.254/ error = %v, want an error containing %q", err, "blocked")
		}
	})

	t.Run("blocks redirect to loopback before dialing", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/target" {
				w.WriteHeader(http.StatusOK)
				return
			}
			port := srv.Listener.Addr().(*net.TCPAddr).Port
			http.Redirect(w, r, "http://127.0.0.1:"+strconv.Itoa(port)+"/target", http.StatusFound)
		}))
		defer srv.Close()

		client := NewSafeHTTPClient(2*time.Second, false)
		defer client.CloseIdleConnections()
		tr := client.Transport.(*http.Transport)
		localAddr := srv.Listener.Addr().String()
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, localAddr)
		}

		port := srv.Listener.Addr().(*net.TCPAddr).Port
		startURL := "http://public.example:" + strconv.Itoa(port) + "/"
		res, err := client.Get(startURL)
		if res != nil {
			res.Body.Close()
		}
		if err == nil {
			t.Fatalf("GET %s succeeded, want a blocked redirect error", startURL)
		}
		if !strings.Contains(err.Error(), "blocked") {
			t.Fatalf("GET %s error = %v, want an error containing %q", startURL, err, "blocked")
		}
	})

	t.Run("allows loopback when private addresses are allowed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		client := NewSafeHTTPClient(2*time.Second, true)
		defer client.CloseIdleConnections()

		res, err := client.Get(srv.URL)
		if err != nil {
			t.Fatalf("GET %s with allowPrivate=true: %v", srv.URL, err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", srv.URL, res.StatusCode, http.StatusOK)
		}
	})
}

// newH2TestServer starts a TLS test server that offers HTTP/2 and reports the
// protocol each request arrived on.
func newH2TestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Proto", r.Proto)
		w.WriteHeader(http.StatusOK)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// trustTestServer makes client trust srv's self-signed certificate without
// otherwise changing the safe transport.
func trustTestServer(t *testing.T, client *http.Client, srv *httptest.Server) *http.Transport {
	t.Helper()
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("client.Transport = %T, want *http.Transport", client.Transport)
	}
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	return tr
}

// Some CDNs, including WordPress.com's edge, return 403 to HTTP/1.1 feed
// requests that they serve over HTTP/2. A custom DialContext disables Go's
// automatic HTTP/2 unless the transport opts back in, so guard against
// regressing to HTTP/1.1-only fetches.
func TestSafeHTTPClientNegotiatesHTTP2(t *testing.T) {
	srv := newH2TestServer(t)

	client := NewSafeHTTPClient(2*time.Second, true)
	defer client.CloseIdleConnections()
	trustTestServer(t, client, srv)

	res, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET %s: %v", srv.URL, err)
	}
	defer res.Body.Close()
	if res.ProtoMajor != 2 {
		t.Fatalf("GET %s negotiated %s, want HTTP/2", srv.URL, res.Proto)
	}
	if got := res.Header.Get("X-Proto"); got != "HTTP/2.0" {
		t.Fatalf("server saw protocol %q, want HTTP/2.0", got)
	}
}

func TestSafeHTTPClientBlocksLoopbackOverHTTP2(t *testing.T) {
	srv := newH2TestServer(t)

	client := NewSafeHTTPClient(2*time.Second, false)
	defer client.CloseIdleConnections()
	trustTestServer(t, client, srv)

	res, err := client.Get(srv.URL)
	if res != nil {
		res.Body.Close()
	}
	if err == nil {
		t.Fatalf("GET %s succeeded, want a blocked error", srv.URL)
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("GET %s error = %v, want an error containing %q", srv.URL, err, "blocked")
	}
}

// The safe client must dial targets itself so the SSRF Control check sees
// the real destination address; an environment proxy would bypass it.
func TestSafeHTTPClientIgnoresEnvironmentProxy(t *testing.T) {
	client := NewSafeHTTPClient(2*time.Second, false)
	tr := client.Transport.(*http.Transport)
	if tr.Proxy != nil {
		t.Fatal("safe transport has a Proxy func, want direct dials only")
	}
	if tr.DialTLSContext != nil {
		t.Fatal("safe transport has DialTLSContext, which would bypass the SSRF dialer")
	}
}
