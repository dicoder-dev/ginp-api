package dbs

import (
	"ginp-api/configs"
	"ginp-api/internal/db/mysql"
	"ginp-api/internal/db/pgsql"
	"ginp-api/internal/db/sqlite"
)

func InitDb(dbType string) {
	switch dbType {
	case DbTypeMysql:
		initMysql()
	case DbTypePgsql:
		initPgsql()
	case DbTypeSqlite:
		initSqlite()
	default:
		panic("db type not support")
	}

}

func initMysql() {
	mc := configs.Db.Mysql
	mysql.InitDb(
		mc.Ip,
		mc.Port,
		mc.User,
		mc.Db,
		mc.Pwd,
		mysql.PoolConfig{
			MaxOpenConns:    mc.MaxOpenConns,
			MaxIdleConns:    mc.MaxIdleConns,
			ConnMaxLifetime: mc.ConnMaxLifetime,
			ConnMaxIdleTime: mc.ConnMaxIdleTime,
		},
	)
}

func initPgsql() {
	pc := configs.Db.Pgsql
	pgsql.InitDb(
		pc.Ip,
		pc.Port,
		pc.User,
		pc.Db,
		pc.Pwd,
		pc.SSLMode,
		pc.ConnectTimeout,
		pgsql.PoolConfig{
			MaxOpenConns:    pc.MaxOpenConns,
			MaxIdleConns:    pc.MaxIdleConns,
			ConnMaxLifetime: pc.ConnMaxLifetime,
			ConnMaxIdleTime: pc.ConnMaxIdleTime,
		},
	)
}

func initSqlite() {
	sc := configs.Db.Sqlite
	sqlite.InitdDb(sc.DbPath, sqlite.PoolConfig{
		MaxOpenConns:    sc.MaxOpenConns,
		MaxIdleConns:    sc.MaxIdleConns,
		ConnMaxLifetime: sc.ConnMaxLifetime,
		ConnMaxIdleTime: sc.ConnMaxIdleTime,
	})
}
