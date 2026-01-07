package v1alpha1

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestKubeSherpa_TLSValidation(t *testing.T) {
	tests := []struct {
		name        string
		tlsMode     string
		caCertRef   string
		clientCert  string
		wantErr     bool
		description string
	}{
		{
			name:        "valid TLS mode disable",
			tlsMode:     "disable",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     false,
			description: "disable mode should be valid without certs",
		},
		{
			name:        "valid TLS mode allow",
			tlsMode:     "allow",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     false,
			description: "allow mode should be valid without certs",
		},
		{
			name:        "valid TLS mode prefer",
			tlsMode:     "prefer",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     false,
			description: "prefer mode should be valid without certs",
		},
		{
			name:        "valid TLS mode require",
			tlsMode:     "require",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     false,
			description: "require mode should be valid without CA cert",
		},
		{
			name:        "valid TLS mode verify-ca with CA cert",
			tlsMode:     "verify-ca",
			caCertRef:   "db-ca-cert",
			clientCert:  "",
			wantErr:     false,
			description: "verify-ca mode should be valid with CA cert",
		},
		{
			name:        "valid TLS mode verify-full with CA cert",
			tlsMode:     "verify-full",
			caCertRef:   "db-ca-cert",
			clientCert:  "",
			wantErr:     false,
			description: "verify-full mode should be valid with CA cert",
		},
		{
			name:        "valid TLS mode verify-full with CA and client certs",
			tlsMode:     "verify-full",
			caCertRef:   "db-ca-cert",
			clientCert:  "db-client-cert",
			wantErr:     false,
			description: "verify-full mode should be valid with both certs",
		},
		{
			name:        "invalid TLS mode",
			tlsMode:     "invalid",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     true,
			description: "invalid TLS mode should fail",
		},
		{
			name:        "verify-ca without CA cert",
			tlsMode:     "verify-ca",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     true,
			description: "verify-ca mode should fail without CA cert",
		},
		{
			name:        "verify-full without CA cert",
			tlsMode:     "verify-full",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     true,
			description: "verify-full mode should fail without CA cert",
		},
		{
			name:        "empty TLS mode",
			tlsMode:     "",
			caCertRef:   "",
			clientCert:  "",
			wantErr:     false,
			description: "empty TLS mode should be valid (defaults to disable)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := &KubeSherpa{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kubesherpa",
					Namespace: "default",
				},
				Spec: KubeSherpaSpec{
					DbHost:              "postgres-service",
					DbPort:              5432,
					DbName:              "postgres",
					AdminSecretRef:      "db-secrets",
					TLSMode:             tt.tlsMode,
					CACertSecretRef:     tt.caCertRef,
					ClientCertSecretRef: tt.clientCert,
				},
			}

			warnings, err := k.validateKubeSherpa(k)

			if tt.wantErr && err == nil {
				t.Errorf("%s: expected error but got none", tt.description)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("%s: expected no error but got: %v", tt.description, err)
			}
			if !tt.wantErr && len(warnings) == 0 && tt.clientCert != "" && (tt.tlsMode == "disable" || tt.tlsMode == "allow" || tt.tlsMode == "prefer") {
				t.Errorf("%s: expected warning when client cert is provided with insecure mode", tt.description)
			}
		})
	}
}

func TestKubeSherpa_Defaults(t *testing.T) {
	tests := []struct {
		name     string
		inputTLS string
		wantTLS  string
	}{
		{
			name:     "default TLS mode",
			inputTLS: "",
			wantTLS:  "disable",
		},
		{
			name:     "preserve existing TLS mode",
			inputTLS: "require",
			wantTLS:  "require",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := &KubeSherpa{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kubesherpa",
					Namespace: "default",
				},
				Spec: KubeSherpaSpec{
					DbHost:         "postgres-service",
					DbPort:         5432,
					DbName:         "postgres",
					AdminSecretRef: "db-secrets",
					TLSMode:        tt.inputTLS,
				},
			}

			if err := k.Default(nil, k); err != nil {
				t.Fatalf("Default() failed: %v", err)
			}

			if k.Spec.TLSMode != tt.wantTLS {
				t.Errorf("TLS mode = %v, want %v", k.Spec.TLSMode, tt.wantTLS)
			}
		})
	}
}

func TestKubeSherpa_ValidateCreate(t *testing.T) {
	tests := []struct {
		name    string
		tlsMode string
		wantErr bool
	}{
		{
			name:    "valid create with disable",
			tlsMode: "disable",
			wantErr: false,
		},
		{
			name:    "valid create with require",
			tlsMode: "require",
			wantErr: false,
		},
		{
			name:    "invalid create with bad mode",
			tlsMode: "invalid-mode",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := &KubeSherpa{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-kubesherpa",
					Namespace: "default",
				},
				Spec: KubeSherpaSpec{
					DbHost:         "postgres-service",
					DbPort:         5432,
					DbName:         "postgres",
					AdminSecretRef: "db-secrets",
					TLSMode:        tt.tlsMode,
				},
			}

			_, err := k.ValidateCreate(nil, k)

			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateCreate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestKubeSherpa_ValidateUpdate(t *testing.T) {
	oldK := &KubeSherpa{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-kubesherpa",
			Namespace: "default",
		},
		Spec: KubeSherpaSpec{
			DbHost:         "postgres-service",
			DbPort:         5432,
			DbName:         "postgres",
			AdminSecretRef: "db-secrets",
			TLSMode:        "disable",
		},
	}

	tests := []struct {
		name    string
		tlsMode string
		wantErr bool
	}{
		{
			name:    "valid update to require",
			tlsMode: "require",
			wantErr: false,
		},
		{
			name:    "invalid update to bad mode",
			tlsMode: "invalid-mode",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newK := oldK.DeepCopy()
			newK.Spec.TLSMode = tt.tlsMode

			_, err := newK.ValidateUpdate(nil, oldK, newK)

			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUpdate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestKubeSherpa_ValidateDelete(t *testing.T) {
	k := &KubeSherpa{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-kubesherpa",
			Namespace: "default",
		},
		Spec: KubeSherpaSpec{
			DbHost:  "postgres-service",
			DbPort:  5432,
			TLSMode: "require",
		},
	}

	_, err := k.ValidateDelete(nil, k)
	if err != nil {
		t.Errorf("ValidateDelete() should not return error, got: %v", err)
	}
}
