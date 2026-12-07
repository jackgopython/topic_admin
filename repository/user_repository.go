package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"topic_admin/model"

	"github.com/lib/pq"
)

// UserRepository 用户仓储接口
type UserRepository interface {
	// CreateUser 创建新用户，返回创建后的用户（不含密码哈希）
	CreateUser(ctx context.Context, user *model.User) (*model.User, error)
	// FindByUsername 根据用户名查询用户（含密码哈希，用于登录验证）
	FindByUsername(ctx context.Context, username string) (*model.User, error)
	// FindByID 根据 ID 查询用户（不含密码哈希）
	FindByID(ctx context.Context, id int) (*model.User, error)
	// FindByEmail 根据邮箱查询用户
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	// UpdatePassword 更新用户密码哈希
	UpdatePassword(ctx context.Context, id int, passwordHash string) error
}

// userRepository 用户仓储实现
type userRepository struct {
	db *sql.DB
}

// NewUserRepository 创建用户仓储实例
func NewUserRepository(db *sql.DB) UserRepository {
	return &userRepository{db: db}
}

// CreateUser 创建新用户，处理唯一约束冲突
func (r *userRepository) CreateUser(ctx context.Context, user *model.User) (*model.User, error) {
	query := `INSERT INTO topic."user" (username, password_hash, email)
		VALUES ($1, $2, $3)
		RETURNING id, username, email, created_at, updated_at`

	var created model.User
	err := r.db.QueryRowContext(ctx, query,
		user.Username, user.PasswordHash, user.Email,
	).Scan(&created.ID, &created.Username, &created.Email, &created.CreatedAt, &created.UpdatedAt)
	if err != nil {
		// PostgreSQL 唯一约束冲突错误码 23505
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			if pqErr.Constraint == "user_username_key" {
				return nil, model.ErrDuplicateUsername
			}
			if pqErr.Constraint == "user_email_key" {
				return nil, model.ErrDuplicateEmail
			}
			return nil, model.ErrDuplicateUsername
		}
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}
	return &created, nil
}

// FindByUsername 根据用户名查询用户（含密码哈希，用于登录验证）
func (r *userRepository) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	query := `SELECT id, username, password_hash, email, created_at, updated_at
		FROM topic."user" WHERE username = $1`

	var user model.User
	err := r.db.QueryRowContext(ctx, query, username).Scan(
		&user.ID, &user.Username, &user.PasswordHash,
		&user.Email, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}
	return &user, nil
}

// FindByID 根据 ID 查询用户（不含密码哈希）
func (r *userRepository) FindByID(ctx context.Context, id int) (*model.User, error) {
	query := `SELECT id, username, email, created_at, updated_at
		FROM topic."user" WHERE id = $1`

	var user model.User
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID, &user.Username, &user.Email,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}
	return &user, nil
}

// FindByEmail 根据邮箱查询用户
func (r *userRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	query := `SELECT id, username, email, created_at, updated_at
		FROM topic."user" WHERE email = $1`

	var user model.User
	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&user.ID, &user.Username, &user.Email,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}
	return &user, nil
}

// UpdatePassword 更新用户密码哈希和更新时间
func (r *userRepository) UpdatePassword(ctx context.Context, id int, passwordHash string) error {
	query := `UPDATE topic."user" SET password_hash = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2`

	result, err := r.db.ExecContext(ctx, query, passwordHash, id)
	if err != nil {
		return fmt.Errorf("更新密码失败: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数失败: %w", err)
	}
	if rows == 0 {
		return model.ErrUserNotFound
	}
	return nil
}
