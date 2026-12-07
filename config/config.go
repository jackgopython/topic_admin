package config

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	_ "github.com/lib/pq"
)

// ErrJWTSecretRequired JWT 密钥未配置
var ErrJWTSecretRequired = errors.New("JWT_SECRET 环境变量必须配置且不能为空")

// ErrJWTSecretTooShort JWT 密钥长度不足
// 注：HS256 推荐密钥长度至少与哈希输出 (32 字节) 相当；过短的密钥易被暴力破解
var ErrJWTSecretTooShort = errors.New("JWT_SECRET 长度不足，至少需要 32 字节")

// jwtSecretMinLen JWT 签名密钥的最小字节数（HS256 哈希输出大小）
const jwtSecretMinLen = 32

// Config 应用配置
type Config struct {
	DBUser     string
	DBPassword string
	DBName     string
	DBHost     string
	DBPort     string
	DBSSLMode  string
	ServerPort string
	JWTSecret  string // JWT 签名密钥（必须由环境变量提供，不允许使用默认值）

	// 数据库连接池配置
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	DBConnMaxIdleTime time.Duration
}

// LoadConfig 从环境变量加载配置，使用默认值作为后备
// 注：JWTSecret 没有默认值，必须由 JWT_SECRET 环境变量显式提供（有意为之，避免生产
// 误用弱密钥导致认证体系被绕过）。同样数据库密码也只在未显式配置时退化为 "root"，
// 仅用于本地开发。
func LoadConfig() *Config {
	return &Config{
		DBUser:            getEnv("DB_USER", "postgres"),
		DBPassword:        getEnv("DB_PASSWORD", "root"),
		DBName:            getEnv("DB_NAME", "study"),
		DBHost:            getEnv("DB_HOST", "localhost"),
		DBPort:            getEnv("DB_PORT", "5432"),
		DBSSLMode:         getEnv("DB_SSLMODE", "disable"),
		ServerPort:        getEnv("SERVER_PORT", "8181"),
		JWTSecret:         os.Getenv("JWT_SECRET"),
		DBMaxOpenConns:    getEnvInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:    getEnvInt("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetime: time.Duration(getEnvInt("DB_CONN_MAX_LIFETIME_MIN", 5)) * time.Minute,
		DBConnMaxIdleTime: time.Duration(getEnvInt("DB_CONN_MAX_IDLE_TIME_MIN", 1)) * time.Minute,
	}
}

// Validate 校验关键配置项
func (c *Config) Validate() error {
	if c.JWTSecret == "" {
		return ErrJWTSecretRequired
	}
	if len(c.JWTSecret) < jwtSecretMinLen {
		return ErrJWTSecretTooShort
	}
	return nil
}

// GetDSN 获取数据库连接字符串
func (c *Config) GetDSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBUser, c.DBPassword, c.DBName, c.DBSSLMode)
}

// InitDB 初始化数据库连接
func InitDB(cfg *Config) (*sql.DB, error) {
	db, err := sql.Open("postgres", cfg.GetDSN())
	if err != nil {
		return nil, fmt.Errorf("打开数据库连接失败: %w", err)
	}

	// 连接池配置
	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)
	db.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.DBConnMaxIdleTime)

	if err = db.Ping(); err != nil {
		return nil, fmt.Errorf("数据库连接测试失败: %w", err)
	}

	log.Println("成功连接到 PostgreSQL 数据库")

	// 全新数据库时创建 topic schema 与题目主表（已有库直接跳过）
	if err := initBaseTables(db); err != nil {
		return nil, fmt.Errorf("初始化题目表失败: %w", err)
	}

	// 初始化知识点标签相关表
	if err := initTagTables(db); err != nil {
		return nil, fmt.Errorf("初始化标签表失败: %w", err)
	}

	// 初始化用户相关表
	if err := initUserTables(db); err != nil {
		return nil, fmt.Errorf("初始化用户表失败: %w", err)
	}

	// 迁移 subject_topic 表，添加 user_id 列
	if err := migrateSubjectTopicUserID(db); err != nil {
		return nil, fmt.Errorf("迁移 subject_topic 失败: %w", err)
	}

	return db, nil
}

// getEnv 获取环境变量，如果不存在则返回默认值
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvInt 获取整数类型环境变量，如果不存在或解析失败则返回默认值
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// initBaseTables 在全新数据库上创建 topic schema 和 subject_topic 表
//
// 注：先用 to_regclass 判断表是否已存在，存在就什么都不执行（有意为之）。
// 若直接执行 CREATE SCHEMA IF NOT EXISTS，PostgreSQL 会先检查数据库级 CREATE 权限，
// 已有部署中权限受限的业务账号会因此启动失败。
// 列定义根据代码中的读写字段推断，仅用于新环境初始化；user_id 列由后续迁移添加。
func initBaseTables(db *sql.DB) error {
	var exists bool
	if err := db.QueryRow(`SELECT to_regclass('topic.subject_topic') IS NOT NULL`).Scan(&exists); err != nil {
		return fmt.Errorf("检查 subject_topic 表: %w", err)
	}
	if exists {
		return nil
	}

	log.Println("未检测到 topic.subject_topic，开始初始化基础表结构")
	stmts := []string{
		`CREATE SCHEMA IF NOT EXISTS topic`,
		`CREATE TABLE IF NOT EXISTS topic.subject_topic (
			id SERIAL PRIMARY KEY,
			exercise_problems TEXT NOT NULL,
			answer TEXT,
			several INTEGER NOT NULL DEFAULT 1,
			"right" INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("执行建表语句: %w", err)
		}
	}
	return nil
}

// initTagTables 初始化知识点标签相关数据库表
func initTagTables(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS topic.tag (
            id SERIAL PRIMARY KEY,
            name VARCHAR(100) NOT NULL UNIQUE,
            created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
        )`,
		`CREATE INDEX IF NOT EXISTS idx_tag_name ON topic.tag(name)`,
		`CREATE TABLE IF NOT EXISTS topic.problem_tag (
            problem_id INTEGER NOT NULL REFERENCES topic.subject_topic(id) ON DELETE CASCADE,
            tag_id INTEGER NOT NULL REFERENCES topic.tag(id) ON DELETE CASCADE,
            PRIMARY KEY (problem_id, tag_id)
        )`,
		`CREATE INDEX IF NOT EXISTS idx_problem_tag_tag_id ON topic.problem_tag(tag_id)`,
		`CREATE INDEX IF NOT EXISTS idx_problem_tag_problem_id ON topic.problem_tag(problem_id)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// initUserTables 初始化用户相关数据库表
func initUserTables(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS topic."user" (
			id SERIAL PRIMARY KEY,
			username VARCHAR(50) NOT NULL UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			email VARCHAR(255) NOT NULL UNIQUE,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE INDEX IF NOT EXISTS idx_user_username ON topic."user"(username)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

// migrateSubjectTopicUserID 为 subject_topic 表添加 user_id 列的多步迁移
// 幂等设计：可安全多次执行
//
// 注：当 user 表为空但 subject_topic 已有历史数据时，无法回填 user_id，因此
// 跳过 SET NOT NULL 步骤，把列留为 nullable（有意为之，避免首次部署/恢复备份
// 时出现"鸡生蛋"启动死锁——若强制 NOT NULL，进程会启动失败导致连注册接口都
// 进不去）。等有用户注册后下次启动会补齐 NOT NULL 约束。
func migrateSubjectTopicUserID(db *sql.DB) error {
	// Step 1: 添加 nullable 的 user_id 列
	if _, err := db.Exec(`ALTER TABLE topic.subject_topic ADD COLUMN IF NOT EXISTS user_id INTEGER`); err != nil {
		return fmt.Errorf("添加 user_id 列: %w", err)
	}

	// Step 2: 检查 user 表是否非空，决定后续策略
	var userCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM topic."user"`).Scan(&userCount); err != nil {
		return fmt.Errorf("检查用户表: %w", err)
	}

	if userCount == 0 {
		// 没有任何用户：跳过回填和 NOT NULL 设置，等首个用户注册后下次启动补齐
		log.Println("subject_topic 迁移：用户表为空，user_id 暂留 nullable，等待用户注册后下次启动补齐")
		// 仍创建索引（idx 对 nullable 列可用）
		if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_subject_topic_user_id ON topic.subject_topic(user_id)`); err != nil {
			return fmt.Errorf("创建 user_id 索引: %w", err)
		}
		return nil
	}

	// Step 3: 将已有数据的 user_id 回填为系统中第一个用户的 ID
	if _, err := db.Exec(`UPDATE topic.subject_topic SET user_id = (SELECT id FROM topic."user" ORDER BY id LIMIT 1) WHERE user_id IS NULL`); err != nil {
		return fmt.Errorf("回填 user_id: %w", err)
	}

	// Step 4: 将 user_id 列设为 NOT NULL
	if _, err := db.Exec(`ALTER TABLE topic.subject_topic ALTER COLUMN user_id SET NOT NULL`); err != nil {
		return fmt.Errorf("设置 user_id NOT NULL: %w", err)
	}

	// Step 5: 添加外键约束（PostgreSQL 不支持 ADD CONSTRAINT IF NOT EXISTS，先查是否存在）
	var constraintExists bool
	err := db.QueryRow(`SELECT EXISTS (
		SELECT 1 FROM information_schema.table_constraints
		WHERE constraint_name = 'fk_subject_topic_user'
		AND table_schema = 'topic'
		AND table_name = 'subject_topic'
	)`).Scan(&constraintExists)
	if err != nil {
		return fmt.Errorf("检查外键约束: %w", err)
	}
	if !constraintExists {
		if _, err := db.Exec(`ALTER TABLE topic.subject_topic ADD CONSTRAINT fk_subject_topic_user FOREIGN KEY (user_id) REFERENCES topic."user"(id)`); err != nil {
			return fmt.Errorf("添加外键约束: %w", err)
		}
	}

	// Step 6: 创建索引
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_subject_topic_user_id ON topic.subject_topic(user_id)`); err != nil {
		return fmt.Errorf("创建 user_id 索引: %w", err)
	}

	log.Println("subject_topic 表 user_id 迁移完成")
	return nil
}
