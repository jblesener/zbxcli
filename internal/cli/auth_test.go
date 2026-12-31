package cli

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jblesener/zbxcli/v2/internal/profile"
)

type memorySecrets struct {
	values  map[string]string
	failSet bool
}

func (m *memorySecrets) Get(name string) (string, error) {
	value, ok := m.values[name]
	if !ok {
		return "", errors.New("missing")
	}
	return value, nil
}
func (m *memorySecrets) Set(name, value string) error {
	if m.failSet {
		return errors.New("keychain unavailable")
	}
	m.values[name] = value
	return nil
}
func (m *memorySecrets) Delete(name string) error { delete(m.values, name); return nil }

func TestLoginStoresTokenAndRevokesPreviousToken(t *testing.T) {
	var deleted string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := any(true)
		switch req.Method {
		case "apiinfo.version":
			result = "6.0.0"
		case "user.login":
			result = "session"
		case "token.create":
			result = map[string]any{"tokenids": []string{"new-token"}}
		case "token.generate":
			result = []map[string]string{{"tokenid": "new-token", "token": "new-secret"}}
		case "token.delete":
			deleted = "old-token"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
	}))
	defer server.Close()
	secrets := &memorySecrets{values: map[string]string{"default": "old-secret"}}
	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: secrets}
	if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": {URL: "http://old", TokenID: "old-token"}}}); err != nil {
		t.Fatal(err)
	}
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	cmd := NewRootCmd(Dependencies{Store: store, Password: func(_ io.Writer) (string, error) { return "password", nil }})
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	cmd.SetArgs([]string{"auth", "login", "--url", server.URL, "--username", "Admin"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if deleted != "old-token" {
		t.Fatalf("deleted = %q", deleted)
	}
	if got := secrets.values["default"]; got != "new-secret" {
		t.Fatalf("stored token = %q", got)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Profiles["default"].TokenID != "new-token" {
		t.Fatalf("profile = %#v", cfg.Profiles["default"])
	}
	if cfg.Profiles["default"].Username != "Admin" {
		t.Fatalf("profile username = %q", cfg.Profiles["default"].Username)
	}
	if out.Len() == 0 || errOut.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q", out.String(), errOut.String())
	}
}

func TestLoginBootstrapsAndStoresTLSPin(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := any(true)
		switch req.Method {
		case "apiinfo.version":
			result = "6.0.0"
		case "user.login":
			result = "session"
		case "token.create":
			result = map[string]any{"tokenids": []string{"new-token"}}
		case "token.generate":
			result = []map[string]string{{"tokenid": "new-token", "token": "new-secret"}}
		case "user.logout":
			result = true
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
	}))
	defer server.Close()

	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{}}}
	cmd := NewRootCmd(Dependencies{Store: store, Password: func(_ io.Writer) (string, error) { return "password", nil }})
	cmd.SetArgs([]string{"auth", "login", "--url", server.URL, "--username", "Admin", "--insecure-skip-tls-verify"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Profiles["default"].TLSThumbprint; got == "" {
		t.Fatal("TLS thumbprint was not stored")
	}
}

func TestProfileAPIPinsLegacyTrustedProfile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := any("6.0.0")
		if req.Method == "item.get" {
			result = []map[string]string{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
	}))
	defer server.Close()

	originalTransport := http.DefaultTransport
	transport := originalTransport.(*http.Transport).Clone()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig.RootCAs = roots
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{"default": "token"}}}
	if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": {URL: server.URL, TokenID: "1"}}}); err != nil {
		t.Fatal(err)
	}
	cmd := NewRootCmd(Dependencies{Store: store})
	cmd.SetArgs([]string{"get", "item"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Profiles["default"].TLSThumbprint; got == "" {
		t.Fatal("legacy profile was not pinned")
	}
}

func TestLoginTLSOptionsRequiresExplicitPinReplacement(t *testing.T) {
	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{}}}
	pin := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": {TLSThumbprint: pin}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := loginTLSOptions(store, "default", true, false); err == nil {
		t.Fatal("insecure bootstrap unexpectedly bypassed an existing pin")
	}
	opts, err := loginTLSOptions(store, "default", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.InsecureSkipVerify || opts.Thumbprint != "" {
		t.Fatalf("TLS options = %#v", opts)
	}
}

func TestLoginTrustNewCertificateReplacesStoredPin(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := any(true)
		switch req.Method {
		case "apiinfo.version":
			result = "6.0.0"
		case "user.login":
			result = "session"
		case "token.create":
			result = map[string]any{"tokenids": []string{"new-token"}}
		case "token.generate":
			result = []map[string]string{{"tokenid": "new-token", "token": "new-secret"}}
		case "token.delete", "user.logout":
			result = true
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
	}))
	defer server.Close()

	oldPin := "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	secrets := &memorySecrets{values: map[string]string{"default": "old-secret"}}
	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: secrets}
	if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": {URL: server.URL, TokenID: "old-token", TLSThumbprint: oldPin}}}); err != nil {
		t.Fatal(err)
	}
	cmd := NewRootCmd(Dependencies{Store: store, Password: func(_ io.Writer) (string, error) { return "password", nil }})
	cmd.SetArgs([]string{"auth", "login", "--url", server.URL, "--username", "Admin", "--trust-new-certificate", "--insecure-skip-tls-verify"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Profiles["default"].TLSThumbprint; got == "" || got == oldPin {
		t.Fatalf("TLS thumbprint = %q", got)
	}
}

func TestParseExpiry(t *testing.T) {
	if expiry, err := parseExpiry("never", now()); err != nil || expiry != nil {
		t.Fatalf("never = %v, %v", expiry, err)
	}
	if _, err := parseExpiry("0d", now()); err == nil {
		t.Fatal("zero-day expiry accepted")
	}
	if _, err := parseExpiry("90d", now()); err != nil {
		t.Fatal(err)
	}
}

func TestTokenShowWritesSelectedToken(t *testing.T) {
	secrets := &memorySecrets{values: map[string]string{"production": "production-secret"}}
	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: secrets}
	if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"production": {URL: "https://zabbix.example"}}}); err != nil {
		t.Fatal(err)
	}
	cmd := NewRootCmd(Dependencies{Store: store})
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"auth", "token", "show", "--profile", "production"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "production-secret\n" {
		t.Fatalf("stdout = %q", got)
	}
	if got := errOut.String(); got != "" {
		t.Fatalf("stderr = %q", got)
	}
}

func TestTokenShowRejectsMissingProfileAndToken(t *testing.T) {
	t.Run("profile", func(t *testing.T) {
		store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{}}}
		cmd := NewRootCmd(Dependencies{Store: store})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"auth", "token", "show"})
		if err := cmd.Execute(); err == nil {
			t.Fatal("auth token show succeeded for missing profile")
		}
		if got := out.String(); got != "" {
			t.Fatalf("stdout = %q", got)
		}
	})
	t.Run("token", func(t *testing.T) {
		store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{}}}
		if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": {URL: "https://zabbix.example"}}}); err != nil {
			t.Fatal(err)
		}
		cmd := NewRootCmd(Dependencies{Store: store})
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"auth", "token", "show"})
		if err := cmd.Execute(); err == nil {
			t.Fatal("auth token show succeeded for missing token")
		}
		if got := out.String(); got != "" {
			t.Fatalf("stdout = %q", got)
		}
	})
}

func now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func TestCleartextHTTPRequiresExplicitPermission(t *testing.T) {
	const http, https = "http://zabbix.example", "https://zabbix.example"
	login := func(args ...string) []string {
		return append([]string{"auth", "login", "--username", "Admin", "--url"}, args...)
	}
	for _, tc := range []struct {
		name          string
		saved         profile.Profile
		args          []string
		refused, warn bool
	}{
		{name: "login http", args: login(http), refused: true},
		{name: "login http allowed", args: login(http, "--allow-insecure-http"), warn: true},
		{name: "login again needs flag", saved: profile.Profile{URL: http, AllowInsecureHTTP: true}, args: login(http), refused: true},
		{name: "login https", args: login(https)},
		{name: "query http", saved: profile.Profile{URL: http}, args: []string{"get", "host"}, refused: true},
		{name: "query http allowed", saved: profile.Profile{URL: http, AllowInsecureHTTP: true}, args: []string{"get", "host"}, warn: true},
		{name: "query https", saved: profile.Profile{URL: https}, args: []string{"get", "host"}},
		{name: "rotate http", saved: profile.Profile{URL: http, Username: "Admin"}, args: []string{"auth", "rotate"}, refused: true},
		{name: "rotate http allowed", saved: profile.Profile{URL: http, Username: "Admin", AllowInsecureHTTP: true}, args: []string{"auth", "rotate"}, warn: true},
		{name: "remove http", saved: profile.Profile{URL: http, TokenID: "1"}, args: []string{"auth", "remove", "default", "--yes"}, refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{"default": "secret"}}}
			if tc.saved.URL != "" {
				if err := store.Save(profile.Config{Profiles: map[string]profile.Profile{"default": tc.saved}}); err != nil {
					t.Fatal(err)
				}
			}
			out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
			cmd := NewRootCmd(Dependencies{Store: store, Password: func(io.Writer) (string, error) {
				t.Error("password was requested")
				return "", nil
			}})
			cmd.SetOut(out)
			cmd.SetErr(errOut)
			cmd.SetArgs(tc.args)
			// A cancelled context stops permitted commands at their first request.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			err := cmd.ExecuteContext(ctx)
			if tc.refused {
				if err == nil || !strings.Contains(err.Error(), "--allow-insecure-http") {
					t.Fatalf("error = %v", err)
				}
			} else if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v", err)
			}
			if got := strings.Contains(errOut.String(), "warning: this Zabbix URL"); got != tc.warn {
				t.Fatalf("warned = %v, stderr = %q", got, errOut.String())
			}
			if strings.Contains(out.String(), "warning:") {
				t.Fatal("warning was written to stdout")
			}
		})
	}
}

func TestLoginSavesHTTPPermission(t *testing.T) {
	// Route the non-loopback HTTP URL through a local proxy that acts as Zabbix.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := any(true)
		switch req.Method {
		case "apiinfo.version":
			result = "7.2.0"
		case "user.login":
			result = "session"
		case "token.create":
			result = map[string]any{"tokenids": []string{"1"}}
		case "token.generate":
			result = []map[string]string{{"tokenid": "1", "token": "secret"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
	}))
	defer server.Close()
	proxy, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := http.DefaultTransport.(*http.Transport)
	original := transport.Proxy
	transport.Proxy = http.ProxyURL(proxy)
	defer func() { transport.Proxy = original }()

	store := &profile.Store{Path: filepath.Join(t.TempDir(), "profiles.json"), Secrets: &memorySecrets{values: map[string]string{}}}
	cmd := NewRootCmd(Dependencies{Store: store, Password: func(io.Writer) (string, error) { return "password", nil }})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"auth", "login", "--url", "http://zabbix.example", "--username", "Admin", "--allow-insecure-http"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles["default"].AllowInsecureHTTP {
		t.Fatalf("profile = %#v", cfg.Profiles["default"])
	}
}
