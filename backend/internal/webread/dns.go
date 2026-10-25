package webread

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"golang.org/x/net/dns/dnsmessage"
	"io"
	"net"
	"net/netip"
	"time"
)

// PublicTLSResolver uses authenticated DNS over TLS to a fixed public resolver.
// It avoids host VPN synthetic/private DNS, has no plaintext/DoH fallback, and
// never accepts a resolver endpoint from web content or a public API caller.
type PublicTLSResolver struct{}

func (PublicTLSResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	if network != "ip" {
		return nil, fail("dns_network_invalid")
	}
	name, e := dnsmessage.NewName(host + ".")
	if e != nil {
		return nil, e
	}
	out := []netip.Addr{}
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		var random [2]byte
		if _, e = rand.Read(random[:]); e != nil {
			return nil, e
		}
		id := binary.BigEndian.Uint16(random[:])
		message := dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: name, Type: kind, Class: dnsmessage.ClassINET}}}
		query, e := message.Pack()
		if e != nil {
			return nil, e
		}
		c, cancel := context.WithTimeout(ctx, 7*time.Second)
		dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{MinVersion: tls.VersionTLS13, ServerName: "dns.quad9.net"}}
		conn, e := dialer.DialContext(c, "tcp", "9.9.9.9:853")
		if e != nil {
			cancel()
			return nil, fail("dns_unavailable")
		}
		deadline, _ := c.Deadline()
		_ = conn.SetDeadline(deadline)
		packet := make([]byte, 2+len(query))
		binary.BigEndian.PutUint16(packet[:2], uint16(len(query)))
		copy(packet[2:], query)
		_, e = conn.Write(packet)
		var length [2]byte
		if e == nil {
			_, e = io.ReadFull(conn, length[:])
		}
		n := int(binary.BigEndian.Uint16(length[:]))
		if n < 12 || n > 8192 {
			e = fail("dns_response_invalid")
		}
		answer := make([]byte, n)
		if e == nil {
			_, e = io.ReadFull(conn, answer)
		}
		conn.Close()
		cancel()
		if e != nil {
			return nil, fail("dns_unavailable")
		}
		var response dnsmessage.Message
		if response.Unpack(answer) != nil || response.ID != id || !response.Response || response.Truncated || response.RCode != dnsmessage.RCodeSuccess || len(response.Questions) != 1 || response.Questions[0] != message.Questions[0] {
			return nil, fail("dns_response_invalid")
		}
		for _, record := range response.Answers {
			switch body := record.Body.(type) {
			case *dnsmessage.AResource:
				out = append(out, netip.AddrFrom4(body.A))
			case *dnsmessage.AAAAResource:
				out = append(out, netip.AddrFrom16(body.AAAA))
			}
		}
	}
	if len(out) == 0 {
		return nil, fail("dns_unavailable")
	}
	return out, nil
}
