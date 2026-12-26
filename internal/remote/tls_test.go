package remote

import (
	"net"
	"reflect"
	"testing"
)

func TestFilterAndSortLANIPs(t *testing.T) {
	candidates := []ifaceCandidate{
		{name: "vEthernet (WSL (Hyper-V firewall))", ip: net.ParseIP("172.28.32.1")},
		{name: "vEthernet (Default Switch)", ip: net.ParseIP("172.25.240.1")},
		{name: "Tailscale", ip: net.ParseIP("100.88.163.16")},
		{name: "docker0", ip: net.ParseIP("172.17.0.1")},
		{name: "Corporate VPN", ip: net.ParseIP("10.8.0.4")},
		{name: "Ethernet", ip: net.ParseIP("192.168.1.3")},
		{name: "Wi-Fi", ip: net.ParseIP("192.168.1.3")}, // duplicate
		{name: "Loopback", ip: net.ParseIP("127.0.0.1")},
		{name: "LinkLocal", ip: net.ParseIP("169.254.1.9")},
	}
	got := filterAndSortLANIPs(candidates)
	want := []string{"192.168.1.3", "10.8.0.4"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
