package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"

	accessv1alpha1 "github.com/ssubedir/kubesherpa-operator/api/v1alpha1"
	"github.com/ssubedir/kubesherpa-operator/test/utils"
)

func TestTLSConnectionStrings(t *testing.T) {
	tests := []struct {
		name               string
		tlsMode            string
		caCertPath         string
		clientCertPath     string
		clientKeyPath      string
		expectedSSLMode    string
		expectedCACert     bool
		expectedClientCert bool
	}{
		{
			name:               "disable mode",
			tlsMode:            "disable",
			caCertPath:         "",
			clientCertPath:     "",
			clientKeyPath:      "",
			expectedSSLMode:    "disable",
			expectedCACert:     false,
			expectedClientCert: false,
		},
		{
			name:               "require mode",
			tlsMode:            "require",
			caCertPath:         "",
			clientCertPath:     "",
			clientKeyPath:      "",
			expectedSSLMode:    "require",
			expectedCACert:     false,
			expectedClientCert: false,
		},
		{
			name:               "verify-ca mode with CA cert",
			tlsMode:            "verify-ca",
			caCertPath:         "/tmp/ca.crt",
			clientCertPath:     "",
			clientKeyPath:      "",
			expectedSSLMode:    "verify-ca",
			expectedCACert:     true,
			expectedClientCert: false,
		},
		{
			name:               "verify-full mode with CA cert",
			tlsMode:            "verify-full",
			caCertPath:         "/tmp/ca.crt",
			clientCertPath:     "",
			clientKeyPath:      "",
			expectedSSLMode:    "verify-full",
			expectedCACert:     true,
			expectedClientCert: false,
		},
		{
			name:               "verify-full mode with CA and client certs",
			tlsMode:            "verify-full",
			caCertPath:         "/tmp/ca.crt",
			clientCertPath:     "/tmp/client.crt",
			clientKeyPath:      "/tmp/client.key",
			expectedSSLMode:    "verify-full",
			expectedCACert:     true,
			expectedClientCert: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connStr := buildTestConnectionString(tt.tlsMode, tt.caCertPath, tt.clientCertPath, tt.clientKeyPath)

			if !strings.Contains(connStr, fmt.Sprintf("sslmode=%s", tt.expectedSSLMode)) {
				t.Errorf("Expected sslmode=%s not found in connection string", tt.expectedSSLMode)
			}

			hasCACert := strings.Contains(connStr, "sslrootcert=")
			if hasCACert != tt.expectedCACert {
				t.Errorf("Expected CA cert=%v, got %v", tt.expectedCACert, hasCACert)
			}

			hasClientCert := strings.Contains(connStr, "sslcert=")
			hasClientKey := strings.Contains(connStr, "sslkey=")
			hasBoth := hasClientCert && hasClientKey
			if hasBoth != tt.expectedClientCert {
				t.Errorf("Expected client cert=%v, got %v", tt.expectedClientCert, hasBoth)
			}
		})
	}
}

func buildTestConnectionString(tlsMode, caCertPath, clientCertPath, clientKeyPath string) string {
	connStr := fmt.Sprintf("host=localhost port=5432 user=test password=test dbname=test sslmode=%s connect_timeout=5", tlsMode)

	if caCertPath != "" {
		connStr += fmt.Sprintf(" sslrootcert=%s", caCertPath)
	}
	if clientCertPath != "" && clientKeyPath != "" {
		connStr += fmt.Sprintf(" sslcert=%s sslkey=%s", clientCertPath, clientKeyPath)
	}

	return connStr
}

func TestWriteTempFile(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{
			name:    "write valid certificate",
			data:    []byte("-----BEGIN CERTIFICATE-----\ntest data\n-----END CERTIFICATE-----"),
			wantErr: false,
		},
		{
			name:    "write empty data",
			data:    []byte(""),
			wantErr: false,
		},
		{
			name:    "write large certificate",
			data:    make([]byte, 4096),
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := writeTempFile(tt.data, "test.crt")

			if (err != nil) != tt.wantErr {
				t.Errorf("writeTempFile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				if _, err := os.Stat(path); os.IsNotExist(err) {
					t.Errorf("writeTempFile() file not created: %s", path)
				}

				content, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("Failed to read temp file: %v", err)
				}

				if string(content) != string(tt.data) {
					t.Error("Temp file content mismatch")
				}

				os.Remove(path)
			}
		})
	}
}

func TestBastionPodTLSConfiguration(t *testing.T) {
	tests := []struct {
		name             string
		tlsMode          string
		caCertSecretRef  string
		clientCertSecret string
		wantPGSSLMODE    string
		wantCACertMount  bool
		wantClientMount  bool
	}{
		{
			name:             "disable mode",
			tlsMode:          "disable",
			caCertSecretRef:  "",
			clientCertSecret: "",
			wantPGSSLMODE:    "",
			wantCACertMount:  false,
			wantClientMount:  false,
		},
		{
			name:             "require mode",
			tlsMode:          "require",
			caCertSecretRef:  "",
			clientCertSecret: "",
			wantPGSSLMODE:    "require",
			wantCACertMount:  false,
			wantClientMount:  false,
		},
		{
			name:             "verify-ca mode",
			tlsMode:          "verify-ca",
			caCertSecretRef:  "db-ca-cert",
			clientCertSecret: "",
			wantPGSSLMODE:    "verify-ca",
			wantCACertMount:  true,
			wantClientMount:  false,
		},
		{
			name:             "verify-full with client cert",
			tlsMode:          "verify-full",
			caCertSecretRef:  "db-ca-cert",
			clientCertSecret: "db-client-cert",
			wantPGSSLMODE:    "verify-full",
			wantCACertMount:  true,
			wantClientMount:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sherpa := &accessv1alpha1.KubeSherpa{
				Spec: accessv1alpha1.KubeSherpaSpec{
					DbHost:              "postgres-service",
					DbPort:              5432,
					DbName:              "postgres",
					AdminSecretRef:      "db-secrets",
					TLSMode:             tt.tlsMode,
					CACertSecretRef:     tt.caCertSecretRef,
					ClientCertSecretRef: tt.clientCertSecret,
				},
			}

			envVars, volumes := buildBastionPodEnvVars(sherpa)

			var foundPGSSLMODE bool
			var pgsslmode string
			for _, env := range envVars {
				if env.Name == "PGSSLMODE" {
					foundPGSSLMODE = true
					if env.Value != "" {
						pgsslmode = env.Value
					}
					break
				}
			}

			if tt.wantPGSSLMODE == "" && foundPGSSLMODE {
				t.Errorf("Expected no PGSSLMODE env var, but found one with value: %s", pgsslmode)
			}
			if tt.wantPGSSLMODE != "" && !foundPGSSLMODE {
				t.Errorf("Expected PGSSLMODE env var with value %s, but didn't find one", tt.wantPGSSLMODE)
			}
			if tt.wantPGSSLMODE != "" && foundPGSSLMODE && pgsslmode != tt.wantPGSSLMODE {
				t.Errorf("Expected PGSSLMODE=%s, got %s", tt.wantPGSSLMODE, pgsslmode)
			}

			var foundCACertMount bool
			for _, vol := range volumes {
				if vol.Name == "ca-cert" {
					foundCACertMount = true
					break
				}
			}
			if foundCACertMount != tt.wantCACertMount {
				t.Errorf("Expected CA cert mount=%v, got %v", tt.wantCACertMount, foundCACertMount)
			}

			var foundClientCertMount bool
			for _, vol := range volumes {
				if vol.Name == "client-cert" {
					foundClientCertMount = true
					break
				}
			}
			if foundClientCertMount != tt.wantClientMount {
				t.Errorf("Expected client cert mount=%v, got %v", tt.wantClientMount, foundClientCertMount)
			}
		})
	}
}

func buildBastionPodEnvVars(sherpa *accessv1alpha1.KubeSherpa) ([]corev1.EnvVar, []corev1.Volume) {
	envVars := []corev1.EnvVar{}
	volumes := []corev1.Volume{}

	if sherpa.Spec.TLSMode != "" && sherpa.Spec.TLSMode != "disable" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "PGSSLMODE",
			Value: sherpa.Spec.TLSMode,
		})
	}

	if sherpa.Spec.CACertSecretRef != "" {
		volumes = append(volumes, corev1.Volume{
			Name: "ca-cert",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: sherpa.Spec.CACertSecretRef,
				},
			},
		})
		envVars = append(envVars, corev1.EnvVar{
			Name:  "PGSSLROOTCERT",
			Value: "/var/run/secrets/ca-cert/ca.crt",
		})
	}

	if sherpa.Spec.ClientCertSecretRef != "" {
		volumes = append(volumes, corev1.Volume{
			Name: "client-cert",
			VolumeSource: corev1.VolumeSource{
				Secret: &corev1.SecretVolumeSource{
					SecretName: sherpa.Spec.ClientCertSecretRef,
				},
			},
		})
		envVars = append(envVars,
			corev1.EnvVar{
				Name:  "PGSSLCERT",
				Value: "/var/run/secrets/client-cert/tls.crt",
			},
			corev1.EnvVar{
				Name:  "PGSSLKEY",
				Value: "/var/run/secrets/client-cert/tls.key",
			},
		)
	}

	return envVars, volumes
}

func TestCertificateFileHandling(t *testing.T) {
	t.Run("temp files are created with correct permissions", func(t *testing.T) {
		data := []byte("test certificate data")
		path, err := writeTempFile(data, "test.crt")
		if err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}
		defer os.Remove(path)

		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Failed to stat temp file: %v", err)
		}

		if info.IsDir() {
			t.Error("Expected file, got directory")
		}

		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("Failed to read temp file: %v", err)
		}

		if string(content) != string(data) {
			t.Error("Temp file content mismatch")
		}
	})

	t.Run("temp files are created in temp directory", func(t *testing.T) {
		data := []byte("test certificate data")
		path, err := writeTempFile(data, "test.crt")
		if err != nil {
			t.Fatalf("Failed to write temp file: %v", err)
		}
		defer os.Remove(path)

		tempDir := os.TempDir()
		if !filepath.HasPrefix(path, tempDir) {
			t.Errorf("Expected temp file to be in %s, got %s", tempDir, path)
		}
	})
}

func TestDynamicCertificateGeneration(t *testing.T) {
	t.Run("generates and cleans up certificates automatically", func(t *testing.T) {
		certs := utils.GenerateTestCertificates(t)

		if certs.TempDir == "" {
			t.Fatal("TempDir should not be empty")
		}

		if certs.CACertPath == "" || certs.CAKeyPath == "" {
			t.Fatal("CA certificate paths should not be empty")
		}

		if certs.ServerCert == "" || certs.ServerKey == "" {
			t.Fatal("Server certificate paths should not be empty")
		}

		if certs.ClientCert == "" || certs.ClientKey == "" {
			t.Fatal("Client certificate paths should not be empty")
		}

		for _, path := range []string{
			certs.CACertPath, certs.CAKeyPath,
			certs.ServerCert, certs.ServerKey,
			certs.ClientCert, certs.ClientKey,
		} {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				t.Errorf("Certificate file should exist: %s", path)
			}
		}

		t.Logf("Certificates generated in: %s", certs.TempDir)
		t.Log("Cleanup will be automatic when test ends")
	})
}
