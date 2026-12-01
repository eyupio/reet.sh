// Package netguard says whether an address is on the public internet. Every
// place reet connects to an address someone else chose (a skill source, a
// backup destination, an AI provider) asks it, so there is one rule to keep right.
package netguard

import "net"

// notPublic are the ranges, besides what net.IP can name, that are not the
// public internet: "this network", carrier-grade NAT, IETF protocol assignments,
// benchmarking, reserved (including the broadcast address) and the local-use
// NAT64 prefix.
var notPublic = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b:1::/48"} {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}()

// Public reports whether ip is on the public internet: not this machine, a
// private or link-local network, a reserved range or any other non-unicast
// address. An address that carries an IPv4 one (NAT64 64:ff9b::/96,
// 6to4 2002::/16, IPv4-compatible ::/96, SIIT ::ffff:0:0:0/96, Teredo
// 2001::/32) is public only if the IPv4 address inside it is.
func Public(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, n := range notPublic {
		if n.Contains(ip) {
			return false
		}
	}
	if ip16 := ip.To16(); len(ip) == net.IPv6len && ip16 != nil {
		switch {
		case ip16[0] == 0x00 && ip16[1] == 0x64 && ip16[2] == 0xff && ip16[3] == 0x9b && allZero(ip16[4:12]):
			return Public(net.IP(ip16[12:16])) // NAT64
		case ip16[0] == 0x20 && ip16[1] == 0x02:
			return Public(net.IP(ip16[2:6])) // 6to4
		case allZero(ip16[:12]):
			return Public(net.IP(ip16[12:16])) // IPv4-compatible, deprecated
		case allZero(ip16[:8]) && ip16[8] == 0xff && ip16[9] == 0xff && ip16[10] == 0 && ip16[11] == 0:
			return Public(net.IP(ip16[12:16])) // SIIT ::ffff:0:a.b.c.d
		case ip16[0] == 0xfe && ip16[1]&0xc0 == 0xc0:
			return false // deprecated site-local fec0::/10
		case ip16[0] == 0x20 && ip16[1] == 0x01 && ip16[2] == 0 && ip16[3] == 0:
			// Teredo: the server's address, and the client's with every bit flipped.
			client := net.IPv4(^ip16[12], ^ip16[13], ^ip16[14], ^ip16[15])
			return Public(net.IP(ip16[4:8])) && Public(client)
		}
	}
	return true
}

func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}
	return true
}
