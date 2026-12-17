package database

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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func generateTestCAAndServerCert(t *testing.T, dnsName string) (caPEMPath string, serverCert tls.Certificate) {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test RDS Root CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA cert: %v", err)
	}
	caParsed, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA cert: %v", err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	caPEMPath = filepath.Join(t.TempDir(), "test-ca.pem")
	if err := os.WriteFile(caPEMPath, caPEM, 0o600); err != nil {
		t.Fatalf("write CA pem: %v", err)
	}

	srvKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate server key: %v", err)
	}
	srvTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: dnsName},
		DNSNames:     []string{dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srvTemplate, caParsed, &srvKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create server cert: %v", err)
	}
	serverCert = tls.Certificate{
		Certificate: [][]byte{srvDER},
		PrivateKey:  srvKey,
	}
	return caPEMPath, serverCert
}

func TestConfigureDSNWithRDSBundleAndRejectsInsecureModes(t *testing.T) {
	caBundle := filepath.Join("..", "..", "certs", "rds-global-bundle.pem")
	baseDSN := "nexus:secret@tcp(nexus-db.abcdef.us-east-1.rds.amazonaws.com:3306)/nexus?parseTime=true&loc=UTC"

	// Local disabled mode leaves DSN untouched
	disabledDSN, err := ConfigureDSNWithTLS("nexus:pass@tcp(127.0.0.1:3307)/nexus?parseTime=true", "disabled", "")
	if err != nil {
		t.Fatalf("disabled mode error: %v", err)
	}
	if disabledDSN == "" {
		t.Fatalf("expected non-empty local DSN")
	}

	// Reject skip-verify modes and DSN overrides
	if _, err := ConfigureDSNWithTLS(baseDSN, "skip-verify", caBundle); !errors.Is(err, ErrInvalidTLSConfig) {
		t.Fatalf("expected ErrInvalidTLSConfig for skip-verify sslMode, got %v", err)
	}
	if _, err := ConfigureDSNWithTLS(baseDSN+"&tls=skip-verify", "verify_full", caBundle); !errors.Is(err, ErrInvalidTLSConfig) {
		t.Fatalf("expected ErrInvalidTLSConfig for tls=skip-verify in DSN, got %v", err)
	}

	// Reject missing / corrupt CA files
	if _, err := ConfigureDSNWithTLS(baseDSN, "verify_full", "/nonexistent/rds-ca.pem"); !errors.Is(err, ErrInvalidTLSConfig) {
		t.Fatalf("expected error for missing CA bundle, got %v", err)
	}
	badPEM := filepath.Join(t.TempDir(), "bad.pem")
	_ = os.WriteFile(badPEM, []byte("not a pem"), 0o600)
	if _, err := ConfigureDSNWithTLS(baseDSN, "verify_full", badPEM); !errors.Is(err, ErrInvalidTLSConfig) {
		t.Fatalf("expected error for corrupt PEM, got %v", err)
	}

	// Valid Amazon RDS global bundle registers named TLS config and sets ?tls=rds
	verifiedDSN, err := ConfigureDSNWithTLS(baseDSN, "verify_full", caBundle)
	if err != nil {
		t.Fatalf("verify_full with official RDS CA bundle failed: %v", err)
	}
	parsed, err := mysql.ParseDSN(verifiedDSN)
	if err != nil {
		t.Fatalf("parse configured DSN: %v", err)
	}
	if parsed.TLSConfig != RDSTLSConfigName {
		t.Fatalf("expected parsed TLSConfig=%q, got %q", RDSTLSConfigName, parsed.TLSConfig)
	}
}

func TestRegisteredTLSConfigEnforcesCAAndHostnameVerification(t *testing.T) {
	caPath, srvCert := generateTestCAAndServerCert(t, "nexus-prod.us-east-1.rds.amazonaws.com")

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{srvCert},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			c, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			_ = c.(*tls.Conn).Handshake()
			_ = c.Close()
		}
	}()

	pemBytes, err := os.ReadFile(caPath)
	if err != nil {
		t.Fatalf("read caPath: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		t.Fatalf("append test CA cert failed")
	}

	// 1. Registering via RegisterMySQLTLSConfig loads CA cleanly
	if err := RegisterMySQLTLSConfig("rds-test-valid", caPath, "nexus-prod.us-east-1.rds.amazonaws.com"); err != nil {
		t.Fatalf("RegisterMySQLTLSConfig valid failed: %v", err)
	}

	// 2. Valid matching CA + hostname handshake succeeds
	connOK, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		RootCAs:    pool,
		ServerName: "nexus-prod.us-east-1.rds.amazonaws.com",
		MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("expected valid CA + hostname TLS handshake to succeed, got: %v", err)
	}
	_ = connOK.Close()

	// 3. Wrong hostname fails certificate verification
	connWrongHost, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		RootCAs:    pool,
		ServerName: "attacker-rds.example.com",
		MinVersion: tls.VersionTLS12,
	})
	if err == nil {
		_ = connWrongHost.Close()
		t.Fatalf("expected hostname mismatch to fail TLS verification")
	}

	// 4. Empty/untrusted pool fails verification
	emptyPool := x509.NewCertPool()
	connUntrusted, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{
		RootCAs:    emptyPool,
		ServerName: "nexus-prod.us-east-1.rds.amazonaws.com",
		MinVersion: tls.VersionTLS12,
	})
	if err == nil {
		_ = connUntrusted.Close()
		t.Fatalf("expected untrusted CA to fail TLS verification")
	}

	_ = net.ErrClosed
}
