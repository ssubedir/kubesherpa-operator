package database

type ConnectionConfig struct {
	Host           string
	Port           int
	Username       string
	Password       string
	DbName         string
	TLSMode        string
	CACertPath     string
	ClientCertPath string
	ClientKeyPath  string
}

type TLSConfig struct {
	CACertPath     string
	ClientCertPath string
	ClientKeyPath  string
}
