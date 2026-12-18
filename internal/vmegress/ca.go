package vmegress

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"time"
)

const (
	caLife   = 365 * 24 * time.Hour
	leafLife = 24 * time.Hour
	leafSkew = 5 * time.Minute
)

// CA is the proxy's authority. KeyPEM is the private key: never log it or put it in an error.
type CA struct {
	CertPEM []byte `json:"cert"`
	KeyPEM  []byte `json:"key"`
}

func serial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

// NewCA makes an authority valid for a year from now.
func NewCA(now time.Time) (CA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return CA{}, err
	}
	sn, err := serial()
	if err != nil {
		return CA{}, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          sn,
		Subject:               pkix.Name{CommonName: "reet VM proxy"},
		NotBefore:             now.Add(-leafSkew),
		NotAfter:              now.Add(caLife),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return CA{}, err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return CA{}, err
	}
	return CA{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}),
	}, nil
}

func (c CA) cert() (*x509.Certificate, error) {
	b, _ := pem.Decode(c.CertPEM)
	if b == nil {
		return nil, errors.New("the authority's certificate is not PEM")
	}
	return x509.ParseCertificate(b.Bytes)
}

// Expires is the authority's NotAfter, or the zero time if its certificate does not parse.
func (c CA) Expires() time.Time {
	cert, err := c.cert()
	if err != nil {
		return time.Time{}
	}
	return cert.NotAfter
}

// Leaf mints a certificate for host, signed by the authority and never outliving it.
func (c CA) Leaf(host string, now time.Time) (*tls.Certificate, error) {
	caCert, err := c.cert()
	if err != nil {
		return nil, err
	}
	b, _ := pem.Decode(c.KeyPEM)
	if b == nil {
		return nil, errors.New("the authority's key is not PEM")
	}
	caKey, err := x509.ParseECPrivateKey(b.Bytes)
	if err != nil {
		return nil, errors.New("the authority's key does not parse")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	sn, err := serial()
	if err != nil {
		return nil, err
	}
	notAfter := now.Add(leafLife)
	if notAfter.After(caCert.NotAfter) {
		notAfter = caCert.NotAfter
	}
	tmpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    now.Add(-leafSkew),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{host}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

// Anchors is the PEM of every authority not yet expired; ones that do not parse are skipped.
func Anchors(cas []CA, now time.Time) []byte {
	var out []byte
	for _, c := range cas {
		if exp := c.Expires(); exp.After(now) {
			out = append(out, c.CertPEM...)
		}
	}
	return out
}
