// Package action implements lean pipeline actions.
package action

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// HTTPPolicy controls SSRF allowlisting for http_request.
type HTTPPolicy struct {
	AllowCIDRs []*net.IPNet
	AllowHosts map[string]struct{}
}

// NewHTTPPolicy parses CIDR and host allowlists.
func NewHTTPPolicy(cidrs, hosts []string) (*HTTPPolicy, error) {
	p := &HTTPPolicy{AllowHosts: map[string]struct{}{}}
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(strings.TrimSpace(c))
		if err != nil {
			return nil, fmt.Errorf("cidr %q: %w", c, err)
		}
		p.AllowCIDRs = append(p.AllowCIDRs, n)
	}
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h != "" {
			p.AllowHosts[h] = struct{}{}
		}
	}
	return p, nil
}

// CheckURL returns an error if the URL target is blocked.
func (p *HTTPPolicy) CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("scheme not allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return errors.New("empty host")
	}
	if _, ok := p.AllowHosts[host]; ok {
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", host, err)
	}
	for _, ip := range ips {
		if isBlockedIP(ip) && !p.ipAllowed(ip) {
			return fmt.Errorf("blocked address %s for host %s (add allowlist)", ip, host)
		}
	}
	return nil
}

func (p *HTTPPolicy) ipAllowed(ip net.IP) bool {
	for _, n := range p.AllowCIDRs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func isBlockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Cloud metadata
	if ip.Equal(net.ParseIP("169.254.169.254")) {
		return true
	}
	return false
}
