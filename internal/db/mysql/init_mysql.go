package mysql

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var db *gorm.DB

// PoolConfig 数据库连接池配置
// MaxOpenConns 同时打开的最大连接数(含空闲+使用中);<=0 表示不限制
// MaxIdleConns 空闲连接上限;<=0 表示不限制
// ConnMaxLifetime 连接最长存活时间;<=0 表示永不过期(单位:秒)
// ConnMaxIdleTime 空闲连接最长保留时间;<=0 表示不限(单位:秒)
type PoolConfig struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int
	ConnMaxIdleTime int
}

// InitDb 初始化MySQL数据库连接
// 连接方式：IP:端口形式
// pool 推荐设置: MaxOpen=50, MaxIdle=10, ConnMaxLifetime=1800s, ConnMaxIdleTime=300s
// pool 全为 0 时不调 setMax*,沿用 database/sql 默认(无上限 / MaxIdle=2 / 永不过期)
func InitDb(ip, port, userName, dbName, dbPwd string, pool PoolConfig) {
	// 验证必要参数
	if ip == "" || port == "" || userName == "" || dbName == "" || dbPwd == "" {
		panic("MySQL连接参数不能为空：ip, port, userName, dbName, dbPwd 都必须提供")
	}

	newLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags), // io writer
		logger.Config{
			SlowThreshold:             time.Second, // Slow SQL threshold
			LogLevel:                  logger.Warn, // Log level
			IgnoreRecordNotFoundError: true,        // Ignore ErrRecordNotFound error for logger
			ParameterizedQueries:      true,        // Don't include params in the SQL log
			Colorful:                  true,        // Disable color
		},
	)

	// 生成DSN连接字符串
	// loc=Local 让 go-sql-driver 把 time.Time 按进程 time.Local 序列化入 DATETIME。
	// interpolateParams=true:让驱动把参数 inline 到 SQL,减少 prepared statement 占用的连接。
	// 密码 url.QueryEscape,避免特殊字符(@ : / ? #) 拼坏 DSN。
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local&interpolateParams=true",
		userName, url.QueryEscape(dbPwd), ip, port, dbName)

	fmt.Printf("MySQL连接配置：主机=%v, 端口=%v, 数据库=%v\n", ip, port, dbName)

	var err error
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: newLogger, //日志参数
	})

	if err != nil {
		fmt.Println("MySQL连接失败: " + err.Error())
		panic(err)
	}

	// 配置连接池 + 健康检查
	if err := configurePool(db, pool); err != nil {
		fmt.Println("MySQL连接池配置失败: " + err.Error())
		panic(err)
	}

	fmt.Println("MySQL数据库连接成功！")
}

// configurePool 配置连接池参数并 ping 一次
func configurePool(gormDb *gorm.DB, pool PoolConfig) error {
	sqlDB, err := gormDb.DB()
	if err != nil {
		return fmt.Errorf("获取 sql.DB 失败: %w", err)
	}
	if pool.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(pool.MaxOpenConns)
	}
	if pool.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(pool.MaxIdleConns)
	}
	if pool.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(time.Duration(pool.ConnMaxLifetime) * time.Second)
	}
	if pool.ConnMaxIdleTime > 0 {
		sqlDB.SetConnMaxIdleTime(time.Duration(pool.ConnMaxIdleTime) * time.Second)
	}
	// 健康检查:docker compose 起服务时若 DB 还没 ready,这里能直接挂,比第一次查询才报友好
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("ping 数据库失败: %w", err)
	}
	fmt.Printf("MySQL连接池: MaxOpen=%d, MaxIdle=%d, ConnMaxLifetime=%ds, ConnMaxIdleTime=%ds\n",
		pool.MaxOpenConns, pool.MaxIdleConns, pool.ConnMaxLifetime, pool.ConnMaxIdleTime)
	return nil
}

// GetReadDb 获取数据库实例(底层连接池共享,GORM Session 线程安全)
// 调用方需要事务/钩子隔离时,用 db.Session(&gorm.Session{...})
func GetReadDb() *gorm.DB {
	if db == nil {
		panic("数据库未初始化，请先调用 InitDb() 函数")
	}
	return db
}

// GetWriteDb 获取数据库实例(底层连接池共享,GORM Session 线程安全)
// 调用方需要事务/钩子隔离时,用 db.Session(&gorm.Session{...})
func GetWriteDb() *gorm.DB {
	if db == nil {
		panic("数据库未初始化，请先调用 InitDb() 函数")
	}
	return db
}
