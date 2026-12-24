package httpapi

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// clientIP returns the address of the client. X-Forwarded-For counts only when
// the peer is a trusted proxy; then the rightmost untrusted address is the
// client, because everything left of it is under the client's control.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	ip := peerIP(r)
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(hops) {
		if !contains(trusted, ip) {
			break
		}
		next, ok := parseHop(strings.TrimSpace(hop))
		if !ok {
			break
		}
		ip = next
	}
	return ip
}

func peerIP(r *http.Request) netip.Addr {
	peer, _ := netip.ParseAddrPort(r.RemoteAddr)
	return peer.Addr().Unmap().WithZone("")
}

func contains(list []netip.Prefix, a netip.Addr) bool {
	return slices.ContainsFunc(list, func(p netip.Prefix) bool { return p.Contains(a) })
}

// warnAboutProxy logs once if the server seems to be behind a proxy that is not
// trusted. All visitors then share the limits of the proxy's address.
func (s *Server) warnAboutProxy(r *http.Request) {
	if len(r.Header.Values("X-Forwarded-For")) == 0 {
		return
	}
	if peer := peerIP(r); !contains(s.cfg.TrustedProxies, peer) {
		s.proxyWarning.Do(func() {
			s.log.Warn("X-Forwarded-For from an untrusted address was ignored. If this is your reverse proxy, add it to "+
				"CINDERSEAL_TRUSTED_PROXIES; otherwise all visitors share its rate limits and can lock each other out", "peer", peer.String())
		})
	}
}

func parseHop(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		ap, err := netip.ParseAddrPort(s) // some proxies append the port
		if err != nil {
			return a, false
		}
		a = ap.Addr()
	}
	return a.Unmap().WithZone(""), true
}

// clientKey identifies the client for rate limits. One IPv6 user usually
// controls a whole /64, so that is the unit.
func (s *Server) clientKey(r *http.Request) string {
	return limitKey(clientIP(r, s.cfg.TrustedProxies), 64)
}

func limitKey(ip netip.Addr, bits6 int) string {
	if ip.Is6() {
		p, _ := ip.Prefix(bits6)
		return p.String()
	}
	return ip.String()
}
