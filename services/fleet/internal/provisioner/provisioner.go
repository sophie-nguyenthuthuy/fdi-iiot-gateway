// Package provisioner mints per-gateway X.509 client certificates.
//
// In production the CA private key lives in an HSM/KMS and signing happens via
// a remote signer interface; in the local dev stack we sign with the on-disk
// dev CA. The implementation here is the on-disk path — wire the KMS variant
// behind the Signer interface in deploy/prod.
package provisioner

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"

	"github.com/fdi-iiot/services/common/pkg/tenancy"
)

// Signer is the interface we depend on. Local impl loads a PEM key; the KMS
// impl uses AWS KMS Sign / GCP CloudKMS / etc.
type Signer interface {
	Sign(cert *x509.Certificate, parent *x509.Certificate, pub any) ([]byte, error)
}

// Provisioner generates client certs for new gateways.
type Provisioner struct {
	ca       *x509.Certificate
	signer   Signer
	validity time.Duration
}

// NewFromDisk reads a CA cert + key from PEM files (dev only).
func NewFromDisk(caCertPath, caKeyPath string) (*Provisioner, error) {
	certPEM, err := os.ReadFile(caCertPath)
	if err != nil {
		return nil, fmt.Errorf("read ca cert: %w", err)
	}
	cb, _ := pem.Decode(certPEM)
	if cb == nil {
		return nil, errors.New("ca cert: no PEM block")
	}
	ca, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse ca cert: %w", err)
	}
	keyPEM, err := os.ReadFile(caKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read ca key: %w", err)
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, errors.New("ca key: no PEM block")
	}
	key, err := x509.ParsePKCS8PrivateKey(kb.Bytes)
	if err != nil {
		// fall back to RSA
		key, err = x509.ParsePKCS1PrivateKey(kb.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse ca key: %w", err)
		}
	}
	return &Provisioner{
		ca:       ca,
		signer:   &localSigner{key: key},
		validity: 365 * 24 * time.Hour,
	}, nil
}

// IssuedCert is what we hand back to the onboarding workflow.
type IssuedCert struct {
	GatewayID  string    `json:"gateway_id"`
	Tenant     string    `json:"tenant_id"`
	NotBefore  time.Time `json:"not_before"`
	NotAfter   time.Time `json:"not_after"`
	Serial     string    `json:"serial"`
	CertPEM    string    `json:"cert_pem"`
	KeyPEM     string    `json:"key_pem"`
	CAFingerprint string `json:"ca_fingerprint"`
}

// Issue mints a fresh keypair and signs a client cert with CN=gw-<tenant>-<id>.
func (p *Provisioner) Issue(tenant tenancy.TenantID, gatewayID string) (*IssuedCert, error) {
	if !tenancy.Valid(string(tenant)) {
		return nil, tenancy.ErrInvalidTenant
	}
	if gatewayID == "" {
		return nil, errors.New("provisioner: gatewayID required")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("genkey: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, err
	}
	cn := fmt.Sprintf("gw-%s-%s", tenant, gatewayID)
	notBefore := time.Now().Add(-5 * time.Minute)
	notAfter := time.Now().Add(p.validity)

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Country:      []string{"VN"},
			Organization: []string{"FDI IIoT — " + string(tenant)},
			CommonName:   cn,
		},
		NotBefore:   notBefore,
		NotAfter:    notAfter,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := p.signer.Sign(tmpl, p.ca, &key.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	return &IssuedCert{
		GatewayID:     gatewayID,
		Tenant:        string(tenant),
		NotBefore:     notBefore,
		NotAfter:      notAfter,
		Serial:        serial.Text(16),
		CertPEM:       string(certPEM),
		KeyPEM:        string(keyPEM),
		CAFingerprint: fingerprint(p.ca.Raw),
	}, nil
}

func fingerprint(der []byte) string {
	const hex = "0123456789abcdef"
	// SHA256 fingerprint (truncated for human display)
	sum := sha256OfBytes(der)
	out := make([]byte, 0, len(sum)*3)
	for i, b := range sum {
		if i > 0 {
			out = append(out, ':')
		}
		out = append(out, hex[b>>4], hex[b&0xf])
	}
	return string(out)
}

// --- local signer (dev) ---------------------------------------------------

type localSigner struct{ key any }

func (s *localSigner) Sign(cert, parent *x509.Certificate, pub any) ([]byte, error) {
	return x509.CreateCertificate(rand.Reader, cert, parent, pub, s.key)
}
