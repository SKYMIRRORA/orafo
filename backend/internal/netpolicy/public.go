// Package netpolicy owns the common destination-address check for public-only
// HTTP clients. Host allowlists, DNS pinning and redirect rules stay with each
// client; this policy does not grant access to any hostname or network.
package netpolicy

import (
	"net"
	"net/netip"
)

var nonPublicPrefixes = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	// IPv4 translation and tunnel prefixes can route to addresses which do
	// not share the outer IPv6 address's apparent global-unicast properties.
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("100:0:0:1::/64"), // RFC 9780 dummy prefix
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:2::/48"), // RFC 5180 benchmarking
	// ORCHIDs are overlay endpoint identifiers, not ordinary IPv6 HTTP
	// locators (RFC 7343); do not infer HTTP origin safety from the IANA
	// registry's Globally Reachable flag for ORCHIDv2.
	netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"), // RFC 9637 documentation
	netip.MustParsePrefix("5f00::/16"), // RFC 9602 SRv6 SIDs
}

// IsPublicAddr rejects local, reserved and translation destinations. Unmap
// before checking prefixes so IPv4-mapped IPv6 cannot bypass IPv4 restrictions.
func IsPublicAddr(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return false
	}
	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func IsPublicIP(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	return ok && IsPublicAddr(address)
}
