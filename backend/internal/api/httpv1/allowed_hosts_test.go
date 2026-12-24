package httpv1

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/standards"
)

func TestParseAllowedHosts(t *testing.T) {
	t.Parallel()

	got, err := ParseAllowedHosts([]string{"noise.internal", "Build-01", "192.168.1.10", "2001:db8::5", "[2001:db8::6]", "noise.internal."})
	if err != nil {
		t.Fatalf("ParseAllowedHosts: %v", err)
	}

	want := []string{"noise.internal", "Build-01", "192.168.1.10", "2001:db8::5", "2001:db8::6", "noise.internal."}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseAllowedHosts = %v, want %v", got, want)
	}

	got, err = ParseAllowedHosts(nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("ParseAllowedHosts(nil) = %v, %v; want nothing", got, err)
	}
}

// Every refusal quotes the entry it is about and says what is wrong with it.
func TestParseAllowedHostsRefusals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		entry string
		want  string
	}{
		{"", "empty"},
		{"  ", "empty"},
		{"*", "wildcard"},
		{"*.example.com", "wildcard"},
		{"0.0.0.0", "wildcard"},
		{"::", "wildcard"},
		{"[::]", "wildcard"},
		{"0:0:0:0:0:0:0:0", "wildcard"},
		{"::ffff:0.0.0.0", "wildcard"},
		{"0.0.0.0:8080", "port"},
		{"http://noise.internal", "URL"},
		{"noise.internal/api", "URL"},
		{"user@noise.internal", "URL"},
		{"noise.internal:8080", "port"},
		{"192.168.1.10:8080", "port"},
		{"[2001:db8::5]:8080", "port"},
		{"noise.internal:", "port"},
		{"noise.internal,build-01", "host name or an IP address"},
		{"noise internal", "host name or an IP address"},
		{" noise.internal", "host name or an IP address"},
		{"noise..internal", "host name or an IP address"},
		{".", "host name or an IP address"},
		{"noise.internal..", "host name or an IP address"},
		{"192.168.1.10.", "host name or an IP address"},
		{"[noise.internal]", "host name or an IP address"},
		{"[2001:db8::5", "host name or an IP address"},
		{"fe80::1%en0", "host name or an IP address"},
		{"lärm.example", "host name or an IP address"},
		// A browser reads a name that ends in a number as an IPv4 address: 0 is
		// 0.0.0.0.
		{"0", "host name or an IP address"},
		{"192.168.1", "host name or an IP address"},
		{"192.168.1.300", "host name or an IP address"},
		{strings.Repeat("a", 64) + ".example", "host name or an IP address"},
	}

	for _, tc := range cases {
		_, err := ParseAllowedHosts([]string{"noise.internal", tc.entry})
		if err == nil {
			t.Errorf("ParseAllowedHosts accepted %q", tc.entry)

			continue
		}

		if !strings.Contains(err.Error(), `"`+tc.entry+`"`) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("refusal of %q does not name it and %q: %v", tc.entry, tc.want, err)
		}
	}
}

// getHealth asks the handler for its health under a Host header, from an
// origin when one is given.
func getHealth(handler http.Handler, host, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Host = host

	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func newAllowedHostsHandler(t *testing.T, opts ServeOptions) http.Handler {
	t.Helper()

	registry, err := standards.NewRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}

	return NewServeHandler(mustStore(t, "Allowed Hosts"), time.Now, registry, opts)
}

func TestServeHandlerAcceptsTheAllowedHosts(t *testing.T) {
	t.Parallel()

	hosts, err := ParseAllowedHosts([]string{"noise.internal", "192.168.1.10", "[2001:DB8:0::5]", "absolute.internal."})
	if err != nil {
		t.Fatalf("ParseAllowedHosts: %v", err)
	}

	handler := newAllowedHostsHandler(t, ServeOptions{ListenAddr: "lan.example:8080", AllowedHosts: hosts})

	for _, host := range []string{
		"127.0.0.1:8080", "localhost:8080", "[::1]:8080", "lan.example:8080",
		"noise.internal:8080", "NOISE.Internal", "192.168.1.10:8080",
		"[2001:db8::5]:8080", "[2001:db8::5]", "[2001:DB8:0::5]:8080", "absolute.internal.:8080",
	} {
		if rec := getHealth(handler, host, ""); rec.Code != http.StatusOK {
			t.Errorf("host %q: got %d: %s", host, rec.Code, rec.Body.String())
		}
	}

	for _, host := range []string{"attacker.example.com", "sub.noise.internal", "192.168.1.11:8080", "0.0.0.0:8080", "[2001:db8::6]:8080"} {
		rec := getHealth(handler, host, "")
		assertErrorCode(t, rec, http.StatusForbidden, errorCodeForbiddenHost)

		if !strings.Contains(rec.Body.String(), "--allowed-hosts") {
			t.Errorf("the refusal of %q does not mention --allowed-hosts: %s", host, rec.Body.String())
		}
	}
}

// Without the option a wildcard bind stays reachable over loopback alone.
func TestServeHandlerWildcardBindStaysLoopbackByDefault(t *testing.T) {
	t.Parallel()

	handler := newAllowedHostsHandler(t, ServeOptions{ListenAddr: "0.0.0.0:8080"})

	if rec := getHealth(handler, "127.0.0.1:8080", ""); rec.Code != http.StatusOK {
		t.Fatalf("loopback: got %d", rec.Code)
	}

	assertErrorCode(t, getHealth(handler, "192.168.1.10:8080", ""), http.StatusForbidden, errorCodeForbiddenHost)
}

// An allowed host is not an allowed origin: a page on it that calls the API
// across origins still needs --cors-origins.
func TestAllowedHostIsNotACORSOrigin(t *testing.T) {
	t.Parallel()

	const origin = "http://noise.internal:5173"

	for _, tc := range []struct {
		corsOrigins []string
		want        string
	}{
		{nil, ""},
		{[]string{origin}, origin},
	} {
		handler := newAllowedHostsHandler(t, ServeOptions{
			ListenAddr: "0.0.0.0:8080", AllowedHosts: []string{"noise.internal"}, CORSOrigins: tc.corsOrigins,
		})

		rec := getHealth(handler, "noise.internal:8080", origin)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); rec.Code != http.StatusOK || got != tc.want {
			t.Errorf("cors origins %v: status %d, Access-Control-Allow-Origin %q, want 200 and %q", tc.corsOrigins, rec.Code, got, tc.want)
		}
	}
}
