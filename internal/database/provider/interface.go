package provider

import (
	"context"
	"database/sql"
	"time"

	corev1 "k8s.io/api/core/v1"

	database "github.com/ssubedir/kubesherpa-operator/internal/database"
)

type DatabaseProvider interface {
	GetDriverName() string
	BuildConnectionString(config database.ConnectionConfig) string
	CreateUser(ctx context.Context, db *sql.DB, username, password string, expiry time.Time) error
	DropUser(ctx context.Context, db *sql.DB, username string) error
	DropUserOwnedObjects(ctx context.Context, db *sql.DB, username string) error
	GrantPrivileges(ctx context.Context, db *sql.DB, username, dbName string) error
	GetEnvVars(secretName, tlsMode string, tlsConfig database.TLSConfig) []corev1.EnvVar
	GetDefaultPort() int
	GetDefaultDatabase() string
	GetDefaultImage() string
	ValidateTLSMode(mode string) error
	GetDefaultTLSMode() string
	GetMaxUsernameLength() int
	ImportDriver()
}
