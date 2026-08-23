package configs

import "ginp-api/pkg/cfg"

// Db 全局配置变量
var Db = new(DbConfig)

// DbConfig 数据库配置
type DbConfig struct {
	UseType string `default:"mysql"` // 适用的数据库类型: mysql,pgsql,sqlite
	Mysql   MysqlConfig
	Sqlite  SqliteConfig
	Pgsql   PgsqlConfig
}

// 连接池字段说明(每个 db config 都展开 4 个字段,不嵌入 DbPoolConfig,
// 因为 cfg/helper.go 按字段名生成 yaml 路径,嵌入会多一层 db_pool_config 中间层,
// 与 yaml 直观写法冲突):
//   - MaxOpenConns    同时打开的最大连接数(含空闲+使用中);<=0 表示不限制
//   - MaxIdleConns    空闲连接上限;<=0 表示不限制
//   - ConnMaxLifetime 连接最长存活时间(秒);<=0 表示永不过期
//   - ConnMaxIdleTime 空闲连接最长保留时间(秒);<=0 表示不限

// MysqlConfig MySQL配置
type MysqlConfig struct {
	Ip              string `default:"127.0.0.1"`
	Port            string `default:"3306"`
	User            string `default:"root"`
	Pwd             string `default:"123456"`
	Db              string `default:""`
	MaxOpenConns    int    `default:"0"`
	MaxIdleConns    int    `default:"0"`
	ConnMaxLifetime int    `default:"1800"`
	ConnMaxIdleTime int    `default:"300"`
}

// SqliteConfig Sqlite配置
type SqliteConfig struct {
	DbPath          string `default:"data.db"`
	MaxOpenConns    int    `default:"0"`
	MaxIdleConns    int    `default:"0"`
	ConnMaxLifetime int    `default:"1800"`
	ConnMaxIdleTime int    `default:"300"`
}

// PgsqlConfig Pgsql配置
type PgsqlConfig struct {
	Ip              string `default:"127.0.0.1"`
	Port            string `default:"5432"`
	User            string `default:"root"`
	Pwd             string `default:"123456"`
	Db              string `default:""`
	SSLMode         string `default:"disable"` // disable/allow/prefer/require/verify-ca/verify-full
	ConnectTimeout  int    `default:"10"`      // 秒,DSN 连接超时,避免启动卡死
	MaxOpenConns    int    `default:"0"`
	MaxIdleConns    int    `default:"0"`
	ConnMaxLifetime int    `default:"1800"`
	ConnMaxIdleTime int    `default:"300"`
}

func init() {
	cfg.ParseConfigStruct(Db)
}
