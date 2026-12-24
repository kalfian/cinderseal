// Package config reads the CINDERSEAL_* environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
)

type Config struct {
	Addr           string
	DataDir        string
	BaseURL        string // origin only, without a trailing slash
	TrustedProxies []netip.Prefix
}

// HTTPS reports whether users reach the app over HTTPS.
func (c Config) HTTPS() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// Load reads the configuration. Empty variables count as unset.
func Load(getenv func(string) string) (Config, error) {
	get := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}
	c := Config{
		Addr:    get("CINDERSEAL_ADDR", "127.0.0.1:8080"),
		DataDir: get("CINDERSEAL_DATA_DIR", "./data"),
	}
	var errs []error
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		errs = append(errs, fmt.Errorf("CINDERSEAL_ADDR must be host:port or :port: %w", err))
	}
	var err error
	if c.BaseURL, err = parseBaseURL(get("CINDERSEAL_BASE_URL", "http://localhost:8080")); err != nil {
		errs = append(errs, fmt.Errorf("CINDERSEAL_BASE_URL %w", err))
	}
	proxies := get("CINDERSEAL_TRUSTED_PROXIES", "")
	if c.HTTPS() && proxies == "" {
		// Only a proxy can add the HTTPS. Without its address all visitors look
		// like one, and anyone could use up the rate limits of everybody.
		errs = append(errs, errors.New("CINDERSEAL_TRUSTED_PROXIES must name the addresses your HTTPS proxy connects from, "+
			"such as 172.16.0.0/12 for Docker networks, or be \"none\" to let all visitors share one rate limit"))
	}
	none := proxies == "none"
	if none {
		proxies = ""
	}
	for part := range strings.SplitSeq(proxies, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			errs = append(errs, fmt.Errorf("CINDERSEAL_TRUSTED_PROXIES must list CIDRs such as 10.0.0.0/8: %w", err))
			continue
		}
		if p.Bits() == 0 {
			errs = append(errs, errors.New("CINDERSEAL_TRUSTED_PROXIES must not cover all addresses: every visitor could then pretend to be another"))
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, p.Masked())
	}
	if c.HTTPS() && !none && proxies != "" && len(c.TrustedProxies) == 0 && len(errs) == 0 {
		errs = append(errs, errors.New("CINDERSEAL_TRUSTED_PROXIES names no address"))
	}
	return c, errors.Join(errs...)
}

func parseBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("is not a valid URL: %w", err)
	}
	if u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("must be an http or https URL with a host")
	}
	if u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("must not contain a path, query, fragment or credentials")
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return "", errors.New("must use https unless the host is localhost")
	}
	// Browsers send origins in lower case and without the default port.
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else {
		host = strings.TrimSuffix(host, ":80")
	}
	return u.Scheme + "://" + host, nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}
