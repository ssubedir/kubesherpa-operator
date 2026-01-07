package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"

	_ "github.com/go-sql-driver/mysql"

	"github.com/ssubedir/kubesherpa-operator/internal/database"
	"github.com/ssubedir/kubesherpa-operator/internal/database/provider"
)

type MySQLProvider struct{}

func NewMySQLProvider() provider.DatabaseProvider {
	return &MySQLProvider{}
}

func (m *MySQLProvider) GetDriverName() string {
	return "mysql"
}

func (m *MySQLProvider) BuildConnectionString(config database.ConnectionConfig) string {
	connStr := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true",
		config.Username, config.Password, config.Host, config.Port, config.DbName)

	if config.TLSMode == "" || config.TLSMode == "false" || config.TLSMode == "disable" {
		return connStr
	}

	if config.CACertPath == "" && config.ClientCertPath == "" {
		connStr += fmt.Sprintf("&tls=%s", config.TLSMode)
		return connStr
	}

	if config.CACertPath != "" || config.ClientCertPath != "" {
		return ""
	}

	return connStr
}

func (m *MySQLProvider) CreateUser(ctx context.Context, db *sql.DB, username, password string, expiry time.Time) error {
	query := fmt.Sprintf("CREATE USER '%s'@'%%' IDENTIFIED BY '%s'", username, password)
	_, err := db.ExecContext(ctx, query)
	return err
}

func (m *MySQLProvider) DropUser(ctx context.Context, db *sql.DB, username string) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf("DROP USER IF EXISTS '%s'@'%%'", username))
	return err
}

func (m *MySQLProvider) DropUserOwnedObjects(ctx context.Context, db *sql.DB, username string) error {
	_, _ = db.ExecContext(ctx, "FLUSH PRIVILEGES;")
	return nil
}

func (m *MySQLProvider) GrantPrivileges(ctx context.Context, db *sql.DB, username, dbName string) error {
	grantQuery := fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO '%s'@'%%'", dbName, username)
	_, err := db.ExecContext(ctx, grantQuery)
	if err != nil {
		return err
	}

	_, err = db.ExecContext(ctx, "FLUSH PRIVILEGES;")
	return err
}

func (m *MySQLProvider) GetEnvVars(secretName, tlsMode string, tlsConfig database.TLSConfig) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{
			Name: "MYSQL_USER",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "username",
				},
			},
		},
		{
			Name: "MYSQL_PWD",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "password",
				},
			},
		},
		{
			Name: "MYSQL_HOST",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "host",
				},
			},
		},
		{
			Name: "MYSQL_PORT",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "port",
				},
			},
		},
		{
			Name: "MYSQL_TCP_PORT",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "port",
				},
			},
		},
		{
			Name: "USER",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "username",
				},
			},
		},
		{
			Name: "MYSQL_DATABASE",
			ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
					Key:                  "dbname",
				},
			},
		},
	}

	if tlsMode != "" && tlsMode != "false" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "MYSQL_SSL_MODE",
			Value: tlsMode,
		})
	}

	if tlsConfig.CACertPath != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "MYSQL_SSL_CA",
			Value: "/var/run/secrets/ca-cert/ca.crt",
		})
	}

	if tlsConfig.ClientCertPath != "" && tlsConfig.ClientKeyPath != "" {
		envVars = append(envVars,
			corev1.EnvVar{
				Name:  "MYSQL_SSL_CERT",
				Value: "/var/run/secrets/client-cert/tls.crt",
			},
			corev1.EnvVar{
				Name:  "MYSQL_SSL_KEY",
				Value: "/var/run/secrets/client-cert/tls.key",
			},
		)
	}

	return envVars
}

func (m *MySQLProvider) GetDefaultPort() int {
	return 3306
}

func (m *MySQLProvider) GetDefaultDatabase() string {
	return ""
}

func (m *MySQLProvider) GetDefaultImage() string {
	return "mysql:8"
}

func (m *MySQLProvider) ValidateTLSMode(mode string) error {
	validModes := map[string]bool{
		"":            true,
		"true":        true,
		"false":       true,
		"skip-verify": true,
		"preferred":   true,
		"disable":     true,
	}

	if !validModes[mode] {
		return fmt.Errorf("invalid TLS mode: %s, must be one of: true, false, skip-verify, preferred", mode)
	}

	return nil
}

func (m *MySQLProvider) GetDefaultTLSMode() string {
	return "false"
}

func (m *MySQLProvider) GetMaxUsernameLength() int {
	return 32
}

func (m *MySQLProvider) ImportDriver() {
}
