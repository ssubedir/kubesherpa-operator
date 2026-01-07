package cert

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
	"time"

	"github.com/go-logr/logr"
)

const (
	certFileName = "tls.crt"
	keyFileName  = "tls.key"
	certValidity = 365 * 24 * time.Hour
)

func GenerateCert(certDir string) error {
	return GenerateCertIfNeeded(certDir, 0)
}

func GenerateCertIfNeeded(certDir string, rotationDaysThreshold int) error {
	certPath := filepath.Join(certDir, certFileName)
	keyPath := filepath.Join(certDir, keyFileName)

	_, err := os.Stat(certPath)
	if err == nil {
		_, err = os.Stat(keyPath)
		if err == nil {
			if rotationDaysThreshold > 0 {
				cert, err := readCert(certPath)
				if err != nil {
					return fmt.Errorf("failed to read existing certificate: %w", err)
				}

				days := daysUntilExpiry(cert)
				if days > rotationDaysThreshold {
					return nil
				}

				if days <= 1 {
					return regenerateCerts(certDir)
				}

				return regenerateCerts(certDir)
			}
			return nil
		}
	}

	return regenerateCerts(certDir)
}

func readCert(certFile string) (*x509.Certificate, error) {
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read certificate file: %w", err)
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, fmt.Errorf("failed to decode PEM block from certificate file")
	}

	return x509.ParseCertificate(block.Bytes)
}

func daysUntilExpiry(cert *x509.Certificate) int {
	now := time.Now()
	expiry := cert.NotAfter
	duration := expiry.Sub(now)

	days := int(duration.Hours() / 24)
	return days
}

func regenerateCerts(certDir string) error {
	certPEM, keyPEM, err := generateCertificate()
	if err != nil {
		return fmt.Errorf("failed to generate certificate: %w", err)
	}

	if err := writeCertsAtomic(certDir, certPEM, keyPEM); err != nil {
		return fmt.Errorf("failed to write certificates: %w", err)
	}

	return nil
}

func generateCertificate() ([]byte, []byte, error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate RSA private key: %w", err)
	}

	serialNumber, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate serial number: %w", err)
	}

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Organization: []string{"kubesherpa"},
			CommonName:   "localhost",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(certValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames: []string{
			"localhost",
			"webhook-service.kubesherpa-system.svc",
			"webhook-service.kubesherpa-system.svc.cluster.local",
		},
		IPAddresses: []net.IP{
			net.ParseIP("127.0.0.1"),
		},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privKey.PublicKey, privKey)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	})

	return certPEM, keyPEM, nil
}

func writeCertsAtomic(certDir string, crtPEM, keyPEM []byte) error {
	if err := os.MkdirAll(certDir, 0755); err != nil {
		return fmt.Errorf("failed to create certificate directory: %w", err)
	}

	certPath := filepath.Join(certDir, certFileName)
	keyPath := filepath.Join(certDir, keyFileName)
	certTmpPath := certPath + ".tmp"
	keyTmpPath := keyPath + ".tmp"

	if err := os.WriteFile(certTmpPath, crtPEM, 0600); err != nil {
		return fmt.Errorf("failed to write certificate file: %w", err)
	}

	if err := os.WriteFile(keyTmpPath, keyPEM, 0600); err != nil {
		os.Remove(certTmpPath)
		return fmt.Errorf("failed to write key file: %w", err)
	}

	if err := os.Rename(certTmpPath, certPath); err != nil {
		os.Remove(certTmpPath)
		os.Remove(keyTmpPath)
		return fmt.Errorf("failed to rename certificate file: %w", err)
	}

	if err := os.Rename(keyTmpPath, keyPath); err != nil {
		os.Remove(keyTmpPath)
		return fmt.Errorf("failed to rename key file: %w", err)
	}

	return nil
}

type CertManager struct {
	CertDir string
	StopCh  chan struct{}
	Logger  logr.Logger
}

func StartRotationMonitor(cm *CertManager, checkInterval time.Duration, rotationDaysThreshold int) {
	if cm == nil {
		return
	}

	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	cm.Logger.Info("certificate rotation monitor started",
		"check-interval", checkInterval,
		"rotation-threshold-days", rotationDaysThreshold)

	for {
		select {
		case <-ticker.C:
			if err := GenerateCertIfNeeded(cm.CertDir, rotationDaysThreshold); err != nil {
				cm.Logger.Error(err, "failed to rotate certificates")
			} else {
				cm.Logger.Info("certificate rotation check completed")
			}
		case <-cm.StopCh:
			cm.Logger.Info("certificate rotation monitor stopped")
			return
		}
	}
}

func VerifyCert(certDir string) (*x509.Certificate, error) {
	certPath := filepath.Join(certDir, certFileName)
	cert, err := readCert(certPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read certificate: %w", err)
	}

	if time.Now().After(cert.NotAfter) {
		return nil, fmt.Errorf("certificate has expired on %s", cert.NotAfter)
	}

	return cert, nil
}
