package mysql

import (
	"database/sql"
	"errors"
	"time"

	driver "github.com/go-sql-driver/mysql"
)

func Open(dsn string) (*sql.DB, error) {
	c, err := driver.ParseDSN(dsn)
	if err != nil || c.DBName == "" {
		return nil, errors.New("DATABASE_DSN must be a MySQL connection string that includes the database name")
	}
	if c.MultiStatements || c.InterpolateParams || c.AllowFallbackToPlaintext || c.TLSConfig == "skip-verify" || c.TLSConfig == "preferred" {
		return nil, errors.New("DATABASE_DSN uses a disallowed query or TLS option")
	}
	c.ClientFoundRows = true
	c.ParseTime = true
	c.Loc = time.UTC
	if c.Params == nil {
		c.Params = map[string]string{}
	}
	c.Params["time_zone"] = "'+00:00'"
	c.Timeout = 3 * time.Second
	c.ReadTimeout = 10 * time.Second
	c.WriteTimeout = 10 * time.Second
	connector, err := driver.NewConnector(c)
	if err != nil {
		return nil, errors.New("could not create a MySQL connection from DATABASE_DSN")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(time.Minute)
	return db, nil
}
