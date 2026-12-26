package remote

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LocalTLSCert holds a persistent self-signed ECDSA P-256 certificate used for
// encrypted peer-to-peer LAN connections when Tailscale is not used. Clients pin
// its SHA-256 DER fingerprint exchanged during pairing.
type LocalTLSCert struct {
	Certificate tls.Certificate
	Fingerprint string
	CertPath    string
	KeyPath     string
}

// LoadOrCreateLocalTLSCert loads remote_tls_cert.pem / remote_tls_key.pem from
// dir, or generates and persists a new ECDSA P-256 certificate covering
// localhost, 127.0.0.1, hostname, and current LAN IPv4 addresses.
func LoadOrCreateLocalTLSCert(dir string) (*LocalTLSCert, error) {
	if dir == "" {
		return generateLocalTLSCert()
	}
	certPath := filepath.Join(dir, "remote_tls_cert.pem")
	keyPath := filepath.Join(dir, "remote_tls_key.pem")

	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, kerr := os.ReadFile(keyPath); kerr == nil {
			if pair, perr := tls.X509KeyPair(certPEM, keyPEM); perr == nil && len(pair.Certificate) > 0 {
				if leaf, xerr := x509.ParseCertificate(pair.Certificate[0]); xerr == nil {
					if time.Now().Add(7 * 24 * time.Hour).Before(leaf.NotAfter) {
						sum := sha256.Sum256(pair.Certificate[0])
						return &LocalTLSCert{
							Certificate: pair,
							Fingerprint: hex.EncodeToString(sum[:]),
							CertPath:    certPath,
							KeyPath:     keyPath,
						}, nil
					}
				}
			}
		}
	}

	lc, certPEM, keyPEM, err := generateLocalTLSCertPEM()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := writeAtomicFile(certPath, certPEM, 0o600); err != nil {
		return nil, err
	}
	if err := writeAtomicFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, err
	}
	lc.CertPath = certPath
	lc.KeyPath = keyPath
	return lc, nil
}

func generateLocalTLSCert() (*LocalTLSCert, error) {
	lc, _, _, err := generateLocalTLSCertPEM()
	return lc, err
}

func generateLocalTLSCertPEM() (*LocalTLSCert, []byte, []byte, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate tls key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("generate tls serial: %w", err)
	}

	dnsNames := []string{"localhost"}
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		dnsNames = append(dnsNames, host)
	}
	ipAddrs := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	for _, ip := range localLANIPs() {
		if parsed := net.ParseIP(ip); parsed != nil {
			ipAddrs = append(ipAddrs, parsed)
		}
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "Orchestrator Local Peer",
			Organization: []string{"Orchestrator"},
		},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses:           ipAddrs,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create tls cert: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("marshal tls key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, nil, nil, err
	}
	sum := sha256.Sum256(der)
	return &LocalTLSCert{
		Certificate: pair,
		Fingerprint: hex.EncodeToString(sum[:]),
	}, certPEM, keyPEM, nil
}

type ifaceCandidate struct {
	name string
	ip   net.IP
}

var virtualIfaceSubstrings = []string{
	"vethernet",
	"wsl",
	"hyper-v",
	"docker",
	"br-",
	"veth",
	"vmware",
	"vmnet",
	"virtualbox",
	"vbox",
	"tailscale",
	"zerotier",
	"utun",
	"wg",
	"tap",
	"tun",
	"teredo",
	"isatap",
}

var (
	tailnetRange = mustCIDR("100.64.0.0/10")
	priv192      = mustCIDR("192.168.0.0/16")
	priv10       = mustCIDR("10.0.0.0/8")
	priv172      = mustCIDR("172.16.0.0/12")
)

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

func isVirtualInterfaceName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, sub := range virtualIfaceSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

func lanIPPriority(ip net.IP) int {
	if priv192.Contains(ip) {
		return 0
	}
	if priv10.Contains(ip) {
		return 1
	}
	if priv172.Contains(ip) {
		return 2
	}
	return 3
}

func filterAndSortLANIPs(candidates []ifaceCandidate) []string {
	type ranked struct {
		ip   string
		rank int
	}
	seen := make(map[string]bool)
	var list []ranked
	for _, c := range candidates {
		if isVirtualInterfaceName(c.name) {
			continue
		}
		if c.ip == nil || c.ip.IsLoopback() || c.ip.IsLinkLocalUnicast() {
			continue
		}
		v4 := c.ip.To4()
		if v4 == nil || tailnetRange.Contains(v4) {
			continue
		}
		text := v4.String()
		if seen[text] {
			continue
		}
		seen[text] = true
		list = append(list, ranked{ip: text, rank: lanIPPriority(v4)})
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].rank < list[j].rank
	})
	out := make([]string, len(list))
	for i, r := range list {
		out[i] = r.ip
	}
	return out
}

func localLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var candidates []ifaceCandidate
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			candidates = append(candidates, ifaceCandidate{name: iface.Name, ip: ip})
		}
	}
	return filterAndSortLANIPs(candidates)
}

func writeAtomicFile(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
