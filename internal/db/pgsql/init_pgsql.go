package pgsql

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"time"

	"gorm.io/driver/postgres"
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

// InitDb 初始化PostgreSQL数据库连接
// 连接方式：IP:端口形式
// sslMode: disable / allow / prefer / require / verify-ca / verify-full
// connectTimeoutSec: DSN 连接超时,避免启动时因 DSN 写错卡死
// pool 推荐: MaxOpen=50, MaxIdle=10, ConnMaxLifetime=1800s, ConnMaxIdleTime=300s
func InitDb(ip, port, userName, dbName, dbPwd, sslMode string, connectTimeoutSec int, pool PoolConfig) {
	// 验证必要参数
	if ip == "" || port == "" || userName == "" || dbName == "" || dbPwd == "" {
		panic("PostgreSQL连接参数不能为空：ip, port, userName, dbName, dbPwd 都必须提供")
	}
	if sslMode == "" {
		sslMode = "disable"
	}
	if connectTimeoutSec <= 0 {
		connectTimeoutSec = 10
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
	// 密码 url.QueryEscape,避免特殊字符(@ : / ? #) 拼坏 DSN
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s connect_timeout=%d TimeZone=Asia/Shanghai",
		ip, userName, url.QueryEscape(dbPwd), dbName, port, sslMode, connectTimeoutSec)

	fmt.Printf("PostgreSQL连接配置：主机=%v, 端口=%v, 数据库=%v, sslmode=%v\n", ip, port, dbName, sslMode)

	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: newLogger, //日志参数
	})

	if err != nil {
		fmt.Println("PostgreSQL连接失败: " + err.Error())
		panic(err)
	}

	// 配置连接池 + 健康检查
	if err := configurePool(db, pool); err != nil {
		fmt.Println("PostgreSQL连接池配置失败: " + err.Error())
		panic(err)
	}

	fmt.Println("PostgreSQL数据库连接成功！")

	// 检查用户权限
	checkUserPermissions(db, userName, dbName)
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
	// 健康检查
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("ping 数据库失败: %w", err)
	}
	fmt.Printf("PostgreSQL连接池: MaxOpen=%d, MaxIdle=%d, ConnMaxLifetime=%ds, ConnMaxIdleTime=%ds\n",
		pool.MaxOpenConns, pool.MaxIdleConns, pool.ConnMaxLifetime, pool.ConnMaxIdleTime)
	return nil
}

// checkUserPermissions 检查用户权限
func checkUserPermissions(db *gorm.DB, userName, dbName string) {
	// 检查用户是否有创建表的权限
	var hasCreatePermission bool
	err := db.Raw(`
		SELECT has_schema_privilege($1, 'public', 'CREATE')
		AND has_database_privilege($1, $2, 'CREATE')
	`, userName, dbName).Scan(&hasCreatePermission).Error

	if err != nil {
		fmt.Printf("警告：无法检查用户权限: %v\n", err)
		return
	}

	if !hasCreatePermission {
		fmt.Printf("警告：用户 %s 没有在数据库 %s 的 public schema 中创建表的权限\n", userName, dbName)
		fmt.Println("请执行以下SQL命令授予权限：")
		fmt.Printf("GRANT CREATE ON SCHEMA public TO %s;\n", userName)
		fmt.Printf("GRANT ALL PRIVILEGES ON ALL TABLES IN SCHEMA public TO %s;\n", userName)
		fmt.Printf("GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO %s;\n", userName)
		fmt.Printf("ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO %s;\n", userName)
		fmt.Printf("ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO %s;\n", userName)
	} else {
		fmt.Printf("用户 %s 具有创建表的权限\n", userName)
	}
}

// GetReadDb 获取数据库实例(底层连接池共享,GORM Session 线程安全)
func GetReadDb() *gorm.DB {
	if db == nil {
		panic("数据库未初始化，请先调用 InitDb() 函数")
	}
	return db
}

// GetWriteDb 获取数据库实例(底层连接池共享,GORM Session 线程安全)
func GetWriteDb() *gorm.DB {
	if db == nil {
		panic("数据库未初始化，请先调用 InitDb() 函数")
	}
	return db
}
