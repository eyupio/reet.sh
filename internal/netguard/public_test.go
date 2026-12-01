package netguard

import (
	"net"
	"testing"
)

func TestPublic(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1", "::ffff:10.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "fd00::1", "100.64.0.1", "0.0.0.0", "224.0.0.1", "fe80::1",
		"0.1.2.3", "192.0.0.8", "198.18.0.1", "198.19.255.255", "240.0.0.1", "255.255.255.255", "::ffff:240.0.0.1",
		// NAT64 and 6to4 whose embedded IPv4 is not public, and the local-use NAT64 prefix.
		"64:ff9b::7f00:1", "64:ff9b::a00:5", "64:ff9b::a00:1", "64:ff9b::c0a8:101", "64:ff9b:1::1", "2002:7f00:1::", "2002:0a00:5::1", "2002:a00:1::1", "2002:c0a8:101::1",
		"::7f00:1", "::a00:5", "::ffff:0:7f00:1", "::ffff:0:a00:5", "fec0::1", "feff::1",
		"2001:0:4136:e378:8000:63bf:80ff:fffe", "2001:0:a00:5:8000:63bf:f7f7:f7f7"} {
		if Public(net.ParseIP(ip)) {
			t.Errorf("%s counted as public", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "140.82.112.3", "2606:4700:4700::1", "2606:50c0:8000::154", "198.20.0.1", "223.255.255.1", "64:ff9b::8c52:7003", "2002:8c52:7003::1", "::8c52:7003", "::ffff:0:8c52:7003", "2001:0:4136:e378:8000:63bf:f7f7:f7f7"} {
		if !Public(net.ParseIP(ip)) {
			t.Errorf("%s counted as not public", ip)
		}
	}
}
