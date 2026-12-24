package config

import (
	"net/netip"
	"testing"
)

func load(env map[string]string) (Config, error) {
	return Load(func(k string) string { return env[k] })
}

func TestDefaults(t *testing.T) {
	c, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "127.0.0.1:8080" || c.DataDir != "./data" || c.BaseURL != "http://localhost:8080" || c.TrustedProxies != nil || c.HTTPS() {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestBaseURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://seal.example.com":      "https://seal.example.com",
		"https://Seal.Example.com:443/": "https://seal.example.com",
		"https://seal.example.com:8443": "https://seal.example.com:8443",
		"http://localhost:9000":         "http://localhost:9000",
		"http://127.0.0.1:9000":         "http://127.0.0.1:9000",
		"http://[::1]:80":               "http://[::1]",
		"http://seal.example.com":       "",
		"http://localhost.example.com":  "",
		"http://192.168.1.5":            "",
		"https://example.com/seal":      "",
		"https://example.com?x=1":       "",
		"https://u:p@example.com":       "",
		"ftp://localhost":               "",
		"seal.example.com":              "",
	} {
		c, err := load(map[string]string{"CINDERSEAL_BASE_URL": raw, "CINDERSEAL_TRUSTED_PROXIES": "none"})
		if (err == nil) != (want != "") || c.BaseURL != want {
			t.Errorf("%s: got %q, %v; want %q", raw, c.BaseURL, err, want)
		}
	}
}

func TestOtherVariables(t *testing.T) {
	c, err := load(map[string]string{"CINDERSEAL_TRUSTED_PROXIES": "10.1.2.3/8, fd00::/8,", "CINDERSEAL_BASE_URL": "https://x.test"})
	if err != nil || !c.HTTPS() {
		t.Fatal(c, err)
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[0] != netip.MustParsePrefix("10.0.0.0/8") {
		t.Fatal(c.TrustedProxies)
	}
	for _, v := range []string{",", " , ", "0.0.0.0/0", "10.0.0.0/8,::/0"} {
		if _, err := load(map[string]string{"CINDERSEAL_TRUSTED_PROXIES": v, "CINDERSEAL_BASE_URL": "https://x.test"}); err == nil {
			t.Errorf("proxies %q accepted", v)
		}
	}
	for k, v := range map[string]string{"CINDERSEAL_TRUSTED_PROXIES": "proxy", "CINDERSEAL_ADDR": "8080",
		"CINDERSEAL_BASE_URL": "https://without-proxies.test"} {
		if _, err := load(map[string]string{k: v}); err == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
}
