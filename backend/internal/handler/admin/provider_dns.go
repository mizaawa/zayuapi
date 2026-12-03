package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/sync/errgroup"
)

var (
	errProviderDNS           = errors.New("Provider DNS lookup did not return a usable public address; check the server's DNS or Fake-IP settings")
	errProviderUnsafeAddress = errors.New("Provider resolves to a non-public address; use a public HTTPS endpoint")
	providerFakeRange        = netip.MustParsePrefix("198.18.0.0/15")
	// Fixed HTTPS endpoint, no cookies, redirects, environment proxies or credentials. Only used when
	// every local answer is synthetic. The system TLS trust store authenticates the DNS service.
	providerDNSClient = &http.Client{
		Timeout:       8 * time.Second,
		Transport:     &http.Transport{ForceAttemptHTTP2: true, MaxIdleConns: 2, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

func dialPublicProvider(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errProviderDNS
	}
	answers, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, errProviderDNS
	}
	checked, err := providerDialAddresses(ctx, host, answers, lookupProviderPublicDNS)
	if err != nil {
		return nil, err
	}
	// Pin every attempt to the exact checked IP. No HTTP data is replayed if TCP dialing fails.
	dialer := net.Dialer{Timeout: 3 * time.Second}
	var last error
	for _, ip := range checked {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	if last != nil {
		return nil, last
	}
	return nil, errProviderDNS
}

func providerDialAddresses(ctx context.Context, host string, addresses []netip.Addr, lookup func(context.Context, string) ([]netip.Addr, error)) ([]netip.Addr, error) {
	if len(addresses) == 0 {
		return nil, errProviderDNS
	}
	synthetic := 0
	for _, ip := range addresses {
		if providerFakeRange.Contains(ip.Unmap()) {
			synthetic++
			continue
		}
		if !allowedProviderIP(ip) {
			return nil, errProviderUnsafeAddress
		}
	}
	if synthetic == 0 {
		return addresses, nil
	}
	// Only recover an all-Fake-IP answer to a registrable host. Mixed DNS, private
	// names, IP literals, and other special ranges are never eligible for a retry.
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if synthetic != len(addresses) || !eligibleProviderDNSName(host) || strings.EqualFold(os.Getenv("SUB2API_PROVIDER_FAKE_IP_DNS"), "off") {
		return nil, errProviderUnsafeAddress
	}
	pinned, err := lookup(ctx, host)
	if err != nil || len(pinned) == 0 {
		return nil, errProviderDNS
	}
	for _, ip := range pinned {
		if !allowedProviderIP(ip) {
			return nil, errProviderUnsafeAddress
		}
	}
	return pinned, nil
}

func eligibleProviderDNSName(name string) bool {
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	if _, err := publicsuffix.EffectiveTLDPlusOne(name); err != nil || strings.ContainsAny(name, "%:/[]") {
		return false
	}
	tld := name[strings.LastIndexByte(name, '.')+1:]
	_, icann := publicsuffix.PublicSuffix(tld)
	return icann && tld != "onion" && tld != "arpa"
}

func lookupProviderPublicDNS(ctx context.Context, host string) ([]netip.Addr, error) {
	group, ctx := errgroup.WithContext(ctx)
	types := [2]int{1, 28}
	var answers [2][]netip.Addr
	for i, typ := range types {
		group.Go(func() error {
			ips, err := providerDNSQuery(ctx, host, typ)
			answers[i] = ips
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return append(answers[0], answers[1]...), nil
}

func providerDNSQuery(ctx context.Context, host string, typ int) ([]netip.Addr, error) {
	endpoint := fmt.Sprintf("https://dns.google/resolve?name=%s&type=%d&edns_client_subnet=0.0.0.0/0", url.QueryEscape(host), typ)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errProviderDNS
	}
	resp, err := providerDNSClient.Do(req)
	if err != nil {
		return nil, errProviderDNS
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errProviderDNS
	}
	var data struct {
		Status   int
		TC       bool
		Question []struct {
			Name string
			Type int
		}
		Answer []struct {
			Type int
			Data string
		}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(b) > 65536 || json.Unmarshal(b, &data) != nil || data.Status != 0 || data.TC || len(data.Question) != 1 || !strings.EqualFold(strings.TrimSuffix(data.Question[0].Name, "."), host) || data.Question[0].Type != typ {
		return nil, errProviderDNS
	}
	var out []netip.Addr
	for _, a := range data.Answer {
		if a.Type != typ {
			continue
		}
		ip, err := netip.ParseAddr(a.Data)
		if err != nil || ip.Zone() != "" || (typ == 1) != ip.Is4() {
			return nil, errProviderDNS
		}
		out = append(out, ip)
	}
	return out, nil
}

// providerBlockedPrefixes covers special-purpose ranges that IsGlobalUnicast
// accepts. Translation prefixes (NAT64, 6to4, Teredo) are blocked because they
// can embed a private IPv4 address that a gateway would then reach.
var providerBlockedPrefixes = func() []netip.Prefix {
	blocks := []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:10::/28",
		"2001:20::/28", "2001:db8::/32", "2002::/16", "fc00::/7",
	}
	prefixes := make([]netip.Prefix, 0, len(blocks))
	for _, block := range blocks {
		prefixes = append(prefixes, netip.MustParsePrefix(block))
	}
	return prefixes
}()

func allowedProviderIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, prefix := range providerBlockedPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}
