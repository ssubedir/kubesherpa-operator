package providerfactory

import (
	"fmt"

	"github.com/ssubedir/kubesherpa-operator/internal/database/mysql"
	"github.com/ssubedir/kubesherpa-operator/internal/database/postgres"
	"github.com/ssubedir/kubesherpa-operator/internal/database/provider"
)

func GetProvider(dbType string) (provider.DatabaseProvider, error) {
	if dbType == "" {
		dbType = "postgres"
	}

	switch dbType {
	case "postgres":
		return postgres.NewPostgreSQLProvider(), nil
	case "mysql":
		return mysql.NewMySQLProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported database type: %s", dbType)
	}
}
