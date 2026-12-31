package service

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

const (
	// Apple devices refuse longer-lived certificates, even trusted ones.
	selfSignedLifetime = 825 * 24 * time.Hour
	selfSignedRenew    = 30 * 24 * time.Hour
)

// selfSigned is the certificate the gateway makes for itself. It is kept, so
// a browser or device that was told to trust it doesn't ask again until it is
// replaced shortly before it expires.
type selfSigned struct {
	certFile, keyFile string
	now               func() time.Time

	mu   sync.Mutex
	cert *tls.Certificate
}

func (s *selfSigned) certificate() (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cert == nil {
		if cert, err := tls.LoadX509KeyPair(s.certFile, s.keyFile); err == nil {
			s.cert = &cert
		} else if !os.IsNotExist(err) {
			logger.Error("the self-signed certificate can't be read; making a new one", zap.Error(err))
		}
	}
	if s.cert != nil && s.usable(s.cert) {
		return s.cert, nil
	}
	cert, err := s.create()
	if err != nil {
		if s.cert != nil {
			logger.Error("failed to renew the self-signed certificate", zap.Error(err))
			return s.cert, nil
		}
		return nil, fmt.Errorf("make a self-signed certificate: %w", err)
	}
	s.cert = cert
	return cert, nil
}

func (s *selfSigned) usable(cert *tls.Certificate) bool {
	leaf := cert.Leaf
	if leaf == nil {
		var err error
		if leaf, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
			return false
		}
		cert.Leaf = leaf
	}
	now := s.now()
	return now.After(leaf.NotBefore) && now.Before(leaf.NotAfter.Add(-selfSignedRenew))
}

func (s *selfSigned) create() (*tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	names, addresses := localNames()
	now := s.now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: names[0], Organization: []string{"6DAiNAS OS self-signed"}},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(selfSignedLifetime - 2*time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		// Not a CA: a device that trusts it trusts only this NAS.
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           addresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	// Not filled in by X509KeyPair with the go1.21 defaults in go.work.
	if cert.Leaf, err = x509.ParseCertificate(der); err != nil {
		return nil, err
	}
	// If only one file gets written, the pair doesn't match at the next
	// start and a new one is made.
	if err := writeFileAtomic(s.keyFile, keyPEM, 0o600); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(s.certFile, certPEM, 0o644); err != nil {
		return nil, err
	}
	return &cert, nil
}

// localNames are the names and addresses this machine is reached by on the
// local network. The first name is the host name.
func localNames() ([]string, []net.IP) {
	names := []string{}
	if host, err := os.Hostname(); err == nil && host != "" && host != "localhost" {
		names = append(names, host)
		if !strings.Contains(host, ".") {
			names = append(names, host+".local")
		}
	}
	names = append(names, "localhost")

	addresses := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	interfaces, err := net.Interfaces()
	if err != nil {
		return names, addresses
	}
	for _, i := range interfaces {
		// Container networks aren't how anyone reaches the NAS.
		if strings.HasPrefix(i.Name, "docker") || strings.HasPrefix(i.Name, "br-") || strings.HasPrefix(i.Name, "veth") {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.IsGlobalUnicast() {
				addresses = append(addresses, n.IP)
			}
		}
	}
	return names, addresses
}
