package rasp

import (
	"net/netip"
	"strings"
)

var (
	cgnat      = netip.MustParsePrefix("100.64.0.0/10")
	thisNet    = netip.MustParsePrefix("0.0.0.0/8")
	benchNet   = netip.MustParsePrefix("198.18.0.0/15")
	ietfNet    = netip.MustParsePrefix("192.0.0.0/24")
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
	metadataIP = []netip.Addr{
		netip.MustParseAddr("169.254.169.254"),
		netip.MustParseAddr("169.254.170.2"),
		netip.MustParseAddr("100.100.100.200"),
		netip.MustParseAddr("fd00:ec2::254"),
	}
)

// IsInternalIP reports loopback, private, link-local, unspecified, CGNAT and other non-public addresses.
func IsInternalIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() && nat64.Contains(ip) {
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || cgnat.Contains(ip) || thisNet.Contains(ip) ||
		benchNet.Contains(ip) || ietfNet.Contains(ip)
}

func isMetadataIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, m := range metadataIP {
		if ip == m {
			return true
		}
	}
	return false
}

// parseHostIP parses an IP literal, including the forms inet_aton accepts (2130706433, 0x7f000001,
// 0177.0.0.1, 127.1).
func parseHostIP(host string) (netip.Addr, bool) {
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if i := strings.IndexByte(host, '%'); i >= 0 { // IPv6 zone
		host = host[:i]
	}
	// Host names fail fast here: netip's parse errors allocate.
	for i := 0; i < len(host); i++ {
		if c := host[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '.' || c == ':' || c == 'x' || c == 'X') {
			return netip.Addr{}, false
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip, true
	}
	return parseLooseIPv4(host)
}

func parseLooseIPv4(s string) (netip.Addr, bool) {
	if s == "" || len(s) > 64 {
		return netip.Addr{}, false
	}
	var parts [4]uint64
	n := 0
	for len(s) > 0 {
		if n == 4 {
			return netip.Addr{}, false
		}
		p := s
		if i := strings.IndexByte(s, '.'); i >= 0 {
			p, s = s[:i], s[i+1:]
			if s == "" {
				return netip.Addr{}, false
			}
		} else {
			s = ""
		}
		v, ok := parseIPPart(p)
		if !ok {
			return netip.Addr{}, false
		}
		parts[n] = v
		n++
	}
	var v uint64
	switch n {
	case 1:
		v = parts[0]
		if v > 0xffffffff {
			return netip.Addr{}, false
		}
	case 2:
		if parts[0] > 0xff || parts[1] > 0xffffff {
			return netip.Addr{}, false
		}
		v = parts[0]<<24 | parts[1]
	case 3:
		if parts[0] > 0xff || parts[1] > 0xff || parts[2] > 0xffff {
			return netip.Addr{}, false
		}
		v = parts[0]<<24 | parts[1]<<16 | parts[2]
	case 4:
		for _, x := range parts {
			if x > 0xff {
				return netip.Addr{}, false
			}
		}
		v = parts[0]<<24 | parts[1]<<16 | parts[2]<<8 | parts[3]
	default:
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}), true
}

func parseIPPart(p string) (uint64, bool) {
	if p == "" || len(p) > 12 {
		return 0, false
	}
	base := uint64(10)
	switch {
	case len(p) > 2 && (p[:2] == "0x" || p[:2] == "0X"):
		base, p = 16, p[2:]
	case len(p) > 1 && p[0] == '0':
		base, p = 8, p[1:]
	}
	var v uint64
	for i := 0; i < len(p); i++ {
		d, ok := unhex(p[i])
		if !ok || uint64(d) >= base {
			return 0, false
		}
		v = v*base + uint64(d)
	}
	return v, true
}

// classifyHost reports whether a host name or IP literal is internal, and whether it is a cloud metadata
// endpoint.
func classifyHost(host string) (internal, metadata bool) {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	switch {
	case h == "metadata.google.internal", h == "metadata", h == "instance-data", h == "instance-data.ec2.internal":
		return true, true
	case h == "localhost", strings.HasSuffix(h, ".localhost"), h == "localhost.localdomain", h == "ip6-localhost",
		h == "ip6-loopback", strings.HasSuffix(h, ".internal"), strings.HasSuffix(h, ".local"):
		return true, false
	}
	ip, ok := parseHostIP(h)
	if !ok {
		return false, false
	}
	if isMetadataIP(ip) {
		return true, true
	}
	return IsInternalIP(ip), false
}
