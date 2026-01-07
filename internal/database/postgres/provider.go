package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"

	_ "github.com/lib/pq"

	"github.com/ssubedir/kubesherpa-operator/internal/database"
	"github.com/ssubedir/kubesherpa-operator/internal/database/provider"
)

type PostgreSQLProvider struct{}

func NewPostgreSQLProvider() provider.DatabaseProvider {
	return &PostgreSQLProvider{}
}

func (p *PostgreSQLProvider) GetDriverName() string {
	return "postgres"
}

func (p *PostgreSQLProvider) BuildConnectionString(config database.ConnectionConfig) string {
	connStr := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s connect_timeout=5",
		config.Host, config.Port, config.Username, config.Password, config.DbName, config.TLSMode)

	if config.CACertPath != "" {
		connStr += fmt.Sprintf(" sslrootcert=%s", config.CACertPath)
	}

	if config.ClientCertPath != "" && config.ClientKeyPath != "" {
		connStr += fmt.Sprintf(" sslcert=%s sslkey=%s", config.ClientCertPath, config.ClientKeyPath)
	}

	return connStr
}

func (p *PostgreSQLProvider) CreateUser(ctx context.Context, db *sql.DB, username, password string, expiry time.Time) error {
	query := fmt.Sprintf("CREATE USER %q WITH PASSWORD '%s' VALID UNTIL '%s';", username, password, expiry.Format(time.RFC3339))
	_, err := db.ExecContext(ctx, query)
	return err
}

func (p *PostgreSQLProvider) DropUser(ctx context.Context, db *sql.DB, username string) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf("DROP USER IF EXISTS %q", username))
	return err
}

func (p *PostgreSQLProvider) DropUserOwnedObjects(ctx context.Context, db *sql.DB, username string) error {
	_, _ = db.ExecContext(ctx, fmt.Sprintf("DROP OWNED BY %q", username))
	return nil
}

func (p *PostgreSQLProvider) GrantPrivileges(ctx context.Context, db *sql.DB, username, dbName string) error {
	grantQuery := fmt.Sprintf("GRANT CONNECT ON DATABASE %q TO %q;", dbName, username)
	_, err := db.ExecContext(ctx, grantQuery)
	return err
}

func (p *PostgreSQLProvider) GetEnvVars(secretName, tlsMode string, tlsConfig database.TLSConfig) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{
			Name: "PGUSER",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "username",
				},
			},
		},
		{
			Name: "PGPASSWORD",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "password",
				},
			},
		},
		{
			Name: "PGHOST",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "host",
				},
			},
		},
		{
			Name: "PGPORT",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "port",
				},
			},
		},
		{
			Name: "PGDATABASE",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "dbname",
				},
			},
		},
	}

	if tlsMode != "" && tlsMode != "disable" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "PGSSLMODE",
			Value: tlsMode,
		})
	}

	if tlsConfig.CACertPath != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "PGSSLROOTCERT",
			Value: "/var/run/secrets/ca-cert/ca.crt",
		})
	}

	if tlsConfig.ClientCertPath != "" && tlsConfig.ClientKeyPath != "" {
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

	return envVars
}

func (p *PostgreSQLProvider) GetDefaultPort() int {
	return 5432
}

func (p *PostgreSQLProvider) GetDefaultDatabase() string {
	return "postgres"
}

func (p *PostgreSQLProvider) GetDefaultImage() string {
	return "postgres:alpine"
}

func (p *PostgreSQLProvider) ValidateTLSMode(mode string) error {
	validModes := map[string]bool{
		"disable":     true,
		"allow":       true,
		"prefer":      true,
		"require":     true,
		"verify-ca":   true,
		"verify-full": true,
	}

	if mode == "" {
		return nil
	}

	if !validModes[mode] {
		return fmt.Errorf("invalid TLS mode: %s, must be one of: disable, allow, prefer, require, verify-ca, verify-full", mode)
	}

	return nil
}

func (p *PostgreSQLProvider) GetDefaultTLSMode() string {
	return "disable"
}

func (p *PostgreSQLProvider) GetMaxUsernameLength() int {
	return 63
}

func (p *PostgreSQLProvider) ImportDriver() {
}
