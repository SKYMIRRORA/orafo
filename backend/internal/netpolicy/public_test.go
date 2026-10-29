package netpolicy

import (
	"net"
	"net/netip"
	"testing"
)

func TestPublicDestinationPolicy(t *testing.T) {
	for _, raw := range []string{
		"0.0.0.0", "0.0.0.1", "10.1.2.3", "100.64.0.0", "100.100.100.200", "100.127.255.255",
		"127.0.0.1", "169.254.169.254", "172.16.0.1", "192.0.0.1", "192.0.2.1", "192.168.0.1",
		"198.18.0.0", "198.19.255.255", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "::ffff:100.100.100.200", "::ffff:192.0.2.1", "fc00::1", "fe80::1", "ff02::1",
		"64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe", "64:ff9b:1:ffff:ffff:ffff:ffff:ffff", "100::1", "2001::7f00:1", "2001:db8::1", "2002:7f00:1::",
	} {
		t.Run(raw, func(t *testing.T) {
			if IsPublicAddr(netip.MustParseAddr(raw)) || IsPublicIP(net.ParseIP(raw)) {
				t.Fatal("non-public destination admitted")
			}
		})
	}
	for _, raw := range []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "100.63.255.255", "100.128.0.0", "198.17.255.255", "198.20.0.0", "::ffff:8.8.8.8", "2606:4700:4700::1111"} {
		t.Run(raw, func(t *testing.T) {
			if !IsPublicAddr(netip.MustParseAddr(raw)) || !IsPublicIP(net.ParseIP(raw)) {
				t.Fatal("ordinary public destination rejected")
			}
		})
	}
	if IsPublicIP(nil) || IsPublicIP(net.IP{1, 2, 3}) || IsPublicAddr(netip.Addr{}) || IsPublicAddr(netip.MustParseAddr("2606:4700:4700::1111%eth0")) || IsPublicAddr(netip.MustParseAddr("::ffff:8.8.8.8%eth0")) {
		t.Fatal("invalid or interface-scoped destination admitted")
	}
}

func TestPublicDestinationIANAIPv6SpecialUse(t *testing.T) {
	// These ranges are special-use destinations, not ordinary public HTTP
	// origins. IsGlobalUnicast alone admits them. ORCHIDv2 is an overlay
	// identifier (RFC 7343), despite its registry reachability flag.
	for _, raw := range []string{
		"100:0:0:1::", "100:0:0:1:ffff:ffff:ffff:ffff",
		"2001:2::", "2001:2:0:ffff:ffff:ffff:ffff:ffff",
		"2001:10::", "2001:1f:ffff:ffff:ffff:ffff:ffff:ffff",
		"2001:20::", "2001:2f:ffff:ffff:ffff:ffff:ffff:ffff",
		"3fff::", "3fff:fff:ffff:ffff:ffff:ffff:ffff:ffff",
		"5f00::", "5f00:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
	} {
		t.Run("blocked-"+raw, func(t *testing.T) {
			ip := netip.MustParseAddr(raw)
			t.Logf("Go IsGlobalUnicast=%t", ip.IsGlobalUnicast())
			if IsPublicAddr(ip) || IsPublicIP(net.ParseIP(raw)) {
				t.Fatal("special-use destination admitted as a public HTTP origin")
			}
		})
	}
	// Do not reject the entire IETF 2001::/23 assignment to cover its
	// special-use children: it also contains globally reachable allocations.
	for _, raw := range []string{"2001:1::1", "2001:1::2", "2001:1::3", "2001:3::1", "2001:4:112::1", "2620:4f:8000::1", "2001:4860:4860::8888", "2606:4700:4700::1111"} {
		t.Run("public-"+raw, func(t *testing.T) {
			if !IsPublicAddr(netip.MustParseAddr(raw)) || !IsPublicIP(net.ParseIP(raw)) {
				t.Fatal("globally reachable IPv6 control rejected")
			}
		})
	}
}
