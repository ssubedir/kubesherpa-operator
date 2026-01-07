package utils

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	testCertValidity = 24 * time.Hour // 1 day for tests
)

// TestCertificates holds paths to generated test certificates
type TestCertificates struct {
	TempDir    string
	CACertPath string
	CAKeyPath  string
	ServerCert string
	ServerKey  string
	ClientCert string
	ClientKey  string
}

// GenerateTestCertificates creates temporary SSL certificates for testing
// and returns a TestCertificates struct. Cleanup is handled automatically via t.Cleanup()
func GenerateTestCertificates(t *testing.T) *TestCertificates {
	t.Helper()

	tempDir, err := os.MkdirTemp("", "kubesherpa-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}

	// Register cleanup
	t.Cleanup(func() {
		os.RemoveAll(tempDir)
	})

	certs := &TestCertificates{TempDir: tempDir}

	// Generate CA certificate
	if err := certs.generateCA(); err != nil {
		t.Fatalf("Failed to generate CA certificate: %v", err)
	}

	// Generate server certificate
	if err := certs.generateServerCert(); err != nil {
		t.Fatalf("Failed to generate server certificate: %v", err)
	}

	// Generate client certificate
	if err := certs.generateClientCert(); err != nil {
		t.Fatalf("Failed to generate client certificate: %v", err)
	}

	return certs
}

func (tc *TestCertificates) generateCA() error {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("failed to generate CA private key: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("failed to generate CA serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Test CA"},
			CommonName:   "test-ca",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(testCertValidity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privKey.PublicKey, privKey)
	if err != nil {
		return fmt.Errorf("failed to create CA certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})

	tc.CACertPath = filepath.Join(tc.TempDir, "ca.crt")
	tc.CAKeyPath = filepath.Join(tc.TempDir, "ca.key")

	if err := os.WriteFile(tc.CACertPath, certPEM, 0600); err != nil {
		return fmt.Errorf("failed to write CA certificate: %w", err)
	}

	if err := os.WriteFile(tc.CAKeyPath, keyPEM, 0600); err != nil {
		return fmt.Errorf("failed to write CA key: %w", err)
	}

	return nil
}

func (tc *TestCertificates) generateServerCert() error {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("failed to generate server private key: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("failed to generate server serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Test Server"},
			CommonName:   "postgres-server",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(testCertValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames: []string{
			"localhost",
			"postgres-service",
			"postgres-service.default.svc",
			"postgres-service.default.svc.cluster.local",
		},
		IPAddresses: []net.IP{
			net.ParseIP("127.0.0.1"),
		},
	}

	caKey, err := os.ReadFile(tc.CAKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read CA key: %w", err)
	}

	caCert, err := os.ReadFile(tc.CACertPath)
	if err != nil {
		return fmt.Errorf("failed to read CA certificate: %w", err)
	}

	caCertBlock, _ := pem.Decode(caCert)
	caCertParsed, err := x509.ParseCertificate(caCertBlock.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse CA certificate: %w", err)
	}

	caKeyBlock, _ := pem.Decode(caKey)
	caPrivKey, err := x509.ParsePKCS1PrivateKey(caKeyBlock.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse CA key: %w", err)
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, caCertParsed, &privKey.PublicKey, caPrivKey)
	if err != nil {
		return fmt.Errorf("failed to create server certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})

	tc.ServerCert = filepath.Join(tc.TempDir, "server.crt")
	tc.ServerKey = filepath.Join(tc.TempDir, "server.key")

	if err := os.WriteFile(tc.ServerCert, certPEM, 0600); err != nil {
		return fmt.Errorf("failed to write server certificate: %w", err)
	}

	if err := os.WriteFile(tc.ServerKey, keyPEM, 0600); err != nil {
		return fmt.Errorf("failed to write server key: %w", err)
	}

	return nil
}

func (tc *TestCertificates) generateClientCert() error {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("failed to generate client private key: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("failed to generate client serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"Test Client"},
			CommonName:   "postgres-client",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(testCertValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}

	caKey, err := os.ReadFile(tc.CAKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read CA key: %w", err)
	}

	caCert, err := os.ReadFile(tc.CACertPath)
	if err != nil {
		return fmt.Errorf("failed to read CA certificate: %w", err)
	}

	caCertBlock, _ := pem.Decode(caCert)
	caCertParsed, err := x509.ParseCertificate(caCertBlock.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse CA certificate: %w", err)
	}

	caKeyBlock, _ := pem.Decode(caKey)
	caPrivKey, err := x509.ParsePKCS1PrivateKey(caKeyBlock.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse CA key: %w", err)
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, caCertParsed, &privKey.PublicKey, caPrivKey)
	if err != nil {
		return fmt.Errorf("failed to create client certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})

	tc.ClientCert = filepath.Join(tc.TempDir, "client.crt")
	tc.ClientKey = filepath.Join(tc.TempDir, "client.key")

	if err := os.WriteFile(tc.ClientCert, certPEM, 0600); err != nil {
		return fmt.Errorf("failed to write client certificate: %w", err)
	}

	if err := os.WriteFile(tc.ClientKey, keyPEM, 0600); err != nil {
		return fmt.Errorf("failed to write client key: %w", err)
	}

	return nil
}
