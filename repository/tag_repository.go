package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"topic_admin/model"

	"github.com/lib/pq"
)

// ErrDuplicateTag 标签名称重复错误
var ErrDuplicateTag = errors.New("标签已存在")

// ErrTagNotFound 标签不存在错误
var ErrTagNotFound = errors.New("标签不存在")

// ErrTagInUseByOthers 标签仍被其他用户的题目使用，不允许删除
var ErrTagInUseByOthers = errors.New("标签正被其他用户使用")

// TagRepository 标签仓储接口
type TagRepository interface {
	// FindAllTags 获取所有标签，按名称排序
	FindAllTags(ctx context.Context) ([]model.Tag, error)
	// CreateTag 创建新标签，返回创建后的标签（含 ID 和 CreatedAt）
	CreateTag(ctx context.Context, name string) (*model.Tag, error)
	// DeleteTag 删除指定 ID 的标签（级联删除关联记录）
	// 标签若仍关联其他用户的题目，返回 ErrTagInUseByOthers
	DeleteTag(ctx context.Context, id int, userID int) error
	// GetProblemTags 获取指定题目关联的所有标签
	GetProblemTags(ctx context.Context, problemID int) ([]model.Tag, error)
	// SetProblemTags 替换指定题目的所有标签关联（事务版本）
	SetProblemTags(ctx context.Context, tx *sql.Tx, problemID int, tagIDs []int) error
	// SetProblemTagsNonTx 非事务版本，用于列表页编辑标签
	SetProblemTagsNonTx(ctx context.Context, problemID int, tagIDs []int) error
	// ValidateTagIDs 验证给定的标签 ID 列表是否全部存在
	ValidateTagIDs(ctx context.Context, tagIDs []int) (bool, error)
	// GetTagStats 获取指定用户的知识点统计数据，several 为 nil 时统计所有年级
	GetTagStats(ctx context.Context, userID int, several *int) ([]model.TagStats, error)
	// GetProblemTagsBatch 批量获取多个题目的标签
	GetProblemTagsBatch(ctx context.Context, problemIDs []int) (map[int][]model.Tag, error)
}

// tagRepository 标签仓储实现
type tagRepository struct {
	db *sql.DB
}

// NewTagRepository 创建标签仓储实例
func NewTagRepository(db *sql.DB) TagRepository {
	return &tagRepository{db: db}
}

// FindAllTags 获取所有标签，按名称排序
func (r *tagRepository) FindAllTags(ctx context.Context) ([]model.Tag, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, created_at FROM topic.tag ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("查询标签列表: %w", err)
	}
	defer rows.Close()

	var tags []model.Tag
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("扫描标签数据: %w", err)
		}
		tags = append(tags, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代标签数据: %w", err)
	}
	return tags, nil
}

// CreateTag 创建新标签，处理唯一约束冲突
func (r *tagRepository) CreateTag(ctx context.Context, name string) (*model.Tag, error) {
	query := `INSERT INTO topic.tag (name) VALUES ($1) RETURNING id, name, created_at`
	var t model.Tag
	err := r.db.QueryRowContext(ctx, query, name).Scan(&t.ID, &t.Name, &t.CreatedAt)
	if err != nil {
		// PostgreSQL 唯一约束冲突错误码 23505
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, ErrDuplicateTag
		}
		return nil, fmt.Errorf("创建标签: %w", err)
	}
	return &t, nil
}

// DeleteTag 删除指定 ID 的标签
// 注：标签是全站共享词表，删除会经 ON DELETE CASCADE 清掉所有题目的关联，
// 因此只有在该标签没有被其他用户的题目使用时才允许删除（有意为之，防止越权破坏他人数据）
func (r *tagRepository) DeleteTag(ctx context.Context, id int, userID int) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM topic.tag t
		WHERE t.id = $1
		AND NOT EXISTS (
			SELECT 1 FROM topic.problem_tag pt
			JOIN topic.subject_topic st ON st.id = pt.problem_id
			WHERE pt.tag_id = t.id AND st.user_id IS DISTINCT FROM $2
		)`, id, userID)
	if err != nil {
		return fmt.Errorf("删除标签: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数: %w", err)
	}
	if rows > 0 {
		return nil
	}

	// 未删除：区分"标签不存在"和"被他人使用"
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM topic.tag WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("检查标签是否存在: %w", err)
	}
	if exists {
		return ErrTagInUseByOthers
	}
	return ErrTagNotFound
}

// GetProblemTags 获取指定题目关联的所有标签
func (r *tagRepository) GetProblemTags(ctx context.Context, problemID int) ([]model.Tag, error) {
	query := `SELECT t.id, t.name, t.created_at 
			  FROM topic.tag t 
			  JOIN topic.problem_tag pt ON t.id = pt.tag_id 
			  WHERE pt.problem_id = $1 
			  ORDER BY t.name`
	rows, err := r.db.QueryContext(ctx, query, problemID)
	if err != nil {
		return nil, fmt.Errorf("查询题目标签: %w", err)
	}
	defer rows.Close()

	var tags []model.Tag
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("扫描标签数据: %w", err)
		}
		tags = append(tags, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代标签数据: %w", err)
	}
	return tags, nil
}

// SetProblemTags 替换指定题目的所有标签关联（事务版本，先删后批量插入）
func (r *tagRepository) SetProblemTags(ctx context.Context, tx *sql.Tx, problemID int, tagIDs []int) error {
	// 先删除所有现有关联
	if _, err := tx.ExecContext(ctx, `DELETE FROM topic.problem_tag WHERE problem_id = $1`, problemID); err != nil {
		return fmt.Errorf("清除题目标签关联: %w", err)
	}
	// 去重，避免重复 ID 撞 (problem_id, tag_id) 主键
	tagIDs = dedupeIDs(tagIDs)
	if len(tagIDs) == 0 {
		return nil
	}
	// 批量插入新关联
	placeholders := make([]string, len(tagIDs))
	args := make([]any, 0, len(tagIDs)+1)
	args = append(args, problemID)
	for i, tagID := range tagIDs {
		placeholders[i] = fmt.Sprintf("($1, $%d)", i+2)
		args = append(args, tagID)
	}
	query := fmt.Sprintf(`INSERT INTO topic.problem_tag (problem_id, tag_id) VALUES %s`, strings.Join(placeholders, ","))
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("创建题目标签关联: %w", err)
	}
	return nil
}

// SetProblemTagsNonTx 非事务版本，用于列表页编辑标签
func (r *tagRepository) SetProblemTagsNonTx(ctx context.Context, problemID int, tagIDs []int) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务: %w", err)
	}
	if err := r.SetProblemTags(ctx, tx, problemID, tagIDs); err != nil {
		// 回滚失败仅记录，原始错误优先返回
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return fmt.Errorf("%w（回滚失败: %v）", err, rbErr)
		}
		return err
	}
	return tx.Commit()
}

// ValidateTagIDs 验证给定的标签 ID 列表是否全部存在
func (r *tagRepository) ValidateTagIDs(ctx context.Context, tagIDs []int) (bool, error) {
	// 去重后再比对数量，否则 [1,1] 会因 COUNT=1≠2 被误判为无效
	tagIDs = dedupeIDs(tagIDs)
	if len(tagIDs) == 0 {
		return true, nil
	}
	// 构建 IN 子句
	placeholders := make([]string, len(tagIDs))
	args := make([]any, len(tagIDs))
	for i, id := range tagIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM topic.tag WHERE id IN (%s)`, strings.Join(placeholders, ","))
	var count int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return false, fmt.Errorf("验证标签 ID: %w", err)
	}
	return count == len(tagIDs), nil
}

// GetTagStats 获取指定用户的知识点统计数据，按 wrong 降序排列
// 注：用户与年级过滤放在 LEFT JOIN 的 ON 子句而不是 WHERE，并用 COUNT(st.id) 计数，
// 这样其他用户的题目不会被计入，同时没有题目的标签仍以 0 出现（有意为之）
func (r *tagRepository) GetTagStats(ctx context.Context, userID int, several *int) ([]model.TagStats, error) {
	query := `SELECT t.id, t.name,
				COUNT(st.id) as total,
				COUNT(CASE WHEN st."right" = 0 THEN 1 END) as wrong,
				COUNT(CASE WHEN st."right" = 1 THEN 1 END) as correct
			  FROM topic.tag t
			  LEFT JOIN topic.problem_tag pt ON t.id = pt.tag_id
			  LEFT JOIN topic.subject_topic st ON pt.problem_id = st.id AND st.user_id = $1`

	args := []any{userID}
	if several != nil {
		query += ` AND st.several = $2`
		args = append(args, *several)
	}
	query += ` GROUP BY t.id, t.name ORDER BY wrong DESC, t.name`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询知识点统计: %w", err)
	}
	defer rows.Close()

	var stats []model.TagStats
	for rows.Next() {
		var s model.TagStats
		if err := rows.Scan(&s.ID, &s.Name, &s.Total, &s.Wrong, &s.Correct); err != nil {
			return nil, fmt.Errorf("扫描统计数据: %w", err)
		}
		stats = append(stats, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代统计数据: %w", err)
	}
	return stats, nil
}

// GetProblemTagsBatch 批量获取多个题目的标签
func (r *tagRepository) GetProblemTagsBatch(ctx context.Context, problemIDs []int) (map[int][]model.Tag, error) {
	result := make(map[int][]model.Tag)
	if len(problemIDs) == 0 {
		return result, nil
	}

	placeholders := make([]string, len(problemIDs))
	args := make([]any, len(problemIDs))
	for i, id := range problemIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	query := fmt.Sprintf(`SELECT pt.problem_id, t.id, t.name, t.created_at
			  FROM topic.problem_tag pt
			  JOIN topic.tag t ON pt.tag_id = t.id
			  WHERE pt.problem_id IN (%s)
			  ORDER BY t.name`, strings.Join(placeholders, ","))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("批量查询题目标签: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var problemID int
		var t model.Tag
		if err := rows.Scan(&problemID, &t.ID, &t.Name, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("扫描标签数据: %w", err)
		}
		result[problemID] = append(result[problemID], t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代标签数据: %w", err)
	}
	return result, nil
}

// dedupeIDs 保序去重
func dedupeIDs(ids []int) []int {
	seen := make(map[int]struct{}, len(ids))
	result := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}
