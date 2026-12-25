package remote

import (
	"net"
	"testing"
)

func TestLocalAddressPrefersTailscale(t *testing.T) {
	ip := func(text string) net.Addr { return &net.IPNet{IP: net.ParseIP(text), Mask: net.CIDRMask(24, 32)} }
	addrs := []net.Addr{ip("127.0.0.1"), ip("192.168.1.4"), ip("100.101.2.3")}
	if got := localAddress(addrs, 4546, "a b"); got != "http://100.101.2.3:4546/?token=a+b" {
		t.Fatal(got)
	}
	if got := localAddress(addrs[:2], 4546, "x"); got != "http://192.168.1.4:4546/?token=x" {
		t.Fatal(got)
	}
	if got := localAddress(addrs[:1], 4546, "x"); got != "" {
		t.Fatal(got)
	}
}
