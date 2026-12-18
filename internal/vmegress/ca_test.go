package vmegress

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

func parseCert(t *testing.T, pemBytes []byte) *x509.Certificate {
	t.Helper()
	b, _ := pem.Decode(pemBytes)
	if b == nil {
		t.Fatal("no PEM block")
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestALeafVerifiesAgainstItsAuthority(t *testing.T) {
	now := time.Now()
	ca, err := NewCA(now)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca.CertPEM) {
		t.Fatal("authority not accepted as a root")
	}
	for _, host := range []string{"api.github.com", "127.0.0.1"} {
		leaf, err := ca.Leaf(host, now)
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(leaf.Certificate[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, CurrentTime: now}); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
}

func TestALeafLastsADay(t *testing.T) {
	now := time.Now()
	ca, _ := NewCA(now)
	leaf, err := ca.Leaf("github.com", now)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(leaf.Certificate[0])
	if got := c.NotAfter.Sub(now); got < 23*time.Hour+59*time.Minute || got > 24*time.Hour+time.Minute {
		t.Errorf("leaf lasts %v", got)
	}
	if !c.NotBefore.Before(now) {
		t.Error("leaf starts in the future")
	}
	late := now.Add(364*24*time.Hour + 12*time.Hour)
	l2, err := ca.Leaf("github.com", late)
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := x509.ParseCertificate(l2.Certificate[0])
	if c2.NotAfter.After(ca.Expires()) {
		t.Error("leaf outlives its authority")
	}
}

func TestTheAuthorityLastsAYearAndIsP256(t *testing.T) {
	now := time.Now()
	ca, _ := NewCA(now)
	c := parseCert(t, ca.CertPEM)
	if d := ca.Expires().Sub(now); d < 364*24*time.Hour || d > 366*24*time.Hour {
		t.Errorf("authority lasts %v", d)
	}
	if k, ok := c.PublicKey.(*ecdsa.PublicKey); !ok || k.Curve != elliptic.P256() {
		t.Error("authority key is not ECDSA P-256")
	}
	if !c.IsCA || c.MaxPathLen != 0 || !c.MaxPathLenZero || c.Subject.CommonName != "reet VM proxy" {
		t.Errorf("unexpected authority: %+v", c.Subject)
	}
}

func TestAnchorsHoldBothDuringTheOverlap(t *testing.T) {
	now := time.Now()
	old, _ := NewCA(now.Add(-340 * 24 * time.Hour))
	fresh, _ := NewCA(now)
	if n := len(parseAll(Anchors([]CA{old, fresh}, now))); n != 2 {
		t.Errorf("overlap holds %d authorities, want 2", n)
	}
	if n := len(parseAll(Anchors([]CA{old, fresh}, now.Add(30*24*time.Hour)))); n != 1 {
		t.Errorf("after the old one expires %d remain, want 1", n)
	}
}

func parseAll(p []byte) (out []*x509.Certificate) {
	for {
		var b *pem.Block
		b, p = pem.Decode(p)
		if b == nil {
			return
		}
		if c, err := x509.ParseCertificate(b.Bytes); err == nil {
			out = append(out, c)
		}
	}
}
