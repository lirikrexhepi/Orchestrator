package remote

import (
	"fmt"
	"net"
	"net/url"
)

var tailnet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

func localAddress(addrs []net.Addr, port int, token string) string {
	var home net.IP
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.To4() == nil {
			continue
		}
		if tailnet.Contains(ipNet.IP) {
			home = ipNet.IP
			break
		}
		if home == nil && ipNet.IP.IsPrivate() {
			home = ipNet.IP
		}
	}
	if home == nil {
		return ""
	}
	return fmt.Sprintf("http://%s:%d/?token=%s", home, port, url.QueryEscape(token))
}
