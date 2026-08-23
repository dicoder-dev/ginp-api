// Package dbinit
// @Author: zhangdi
// @File: fixed
// @Version: 1.0.0
// @Date: 2023/11/22 15:15
package sqlite

import (
	"database/sql"
	"fmt"
	"ginp-api/pkg/filehelper"
	"log"
	"os"
	"path/filepath"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// PoolConfig SQLite 连接池配置
// 注意:SQLite 是文件锁,写操作全局串行。MaxOpenConns>1 会让写变成队列等待,
// 这里强制 MaxOpen=1,其它字段仅生效为文档占位,实际只设 MaxOpen/MaxIdle。
type PoolConfig struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime int
	ConnMaxIdleTime int
}

// 固定的数据 不跟随年份的改变而改变，也就是不管哪一年都在同一库同一个文件中保存
func InitdDb(dbPath string, pool PoolConfig) {
	db, err := newDbInstance(dbPath, pool)
	if err != nil {
		log.Println(err.Error())
	}
	fixedDb = db
}

// NewDbInstance 初始化连接Sqlite
func newDbInstance(dbPath string, pool PoolConfig) (*gorm.DB, error) {
	//判断文件夹是否存在，不存在先创建
	baseDir := filepath.Dir(dbPath)
	if !filehelper.FileExists(baseDir) {
		err := os.MkdirAll(baseDir, 0644)
		if err != nil {
			return nil, err
		}
	}
	if !filehelper.FileExists(dbPath) {
		file, err := os.Create(dbPath)
		if err != nil {
			file.Close()
			return nil, err
		}
		file.Close()
	}
	//连接数据库
	db, err := gorm.Open(sqlite.Open(dbPath+"?_pragma=encoding=UTF-8"), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	// 调整连接池参数
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if err := configurePool(sqlDB, pool); err != nil {
		return nil, err
	}

	return db, nil
}

// configurePool SQLite 连接池配置。
// SQLite 文件锁特性:写操作全局串行,所以强制 MaxOpen=1。
// MaxIdle 跟随 pool 配置(<=0 或 >1 时取 1),其它字段即使传入也不生效。
func configurePool(sqlDB *sql.DB, pool PoolConfig) error {
	// SQLite 写锁:无论 pool 给多大,实际 MaxOpen 都强制 1
	sqlDB.SetMaxOpenConns(1)
	maxIdle := pool.MaxIdleConns
	if maxIdle <= 0 || maxIdle > 1 {
		maxIdle = 1
	}
	sqlDB.SetMaxIdleConns(maxIdle)
	// ConnMaxLifetime / ConnMaxIdleTime 对 SQLite 不生效,这里打日志占位
	log.Printf("SQLite连接池: MaxOpen=1(强制), MaxIdle=%d, ConnMaxLifetime=%ds(不生效), ConnMaxIdleTime=%ds(不生效)",
		maxIdle, pool.ConnMaxLifetime, pool.ConnMaxIdleTime)
	// 健康检查
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("ping 数据库失败: %w", err)
	}
	return nil
}
