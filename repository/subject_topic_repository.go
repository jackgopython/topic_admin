package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"topic_admin/model"

	"github.com/lib/pq"
)

// SubjectTopicRepository 题目仓储接口
type SubjectTopicRepository interface {
	FindAll(ctx context.Context, params *model.QueryParams) ([]model.SubjectTopic, error)
	Count(ctx context.Context, params *model.QueryParams) (int, error)
	FindByID(ctx context.Context, id int) (*model.SubjectTopic, error)
	Insert(ctx context.Context, topic *model.SubjectTopic) error
	InsertWithTx(ctx context.Context, tx *sql.Tx, topic *model.SubjectTopic) (int, error)
	BeginTx(ctx context.Context) (*sql.Tx, error)
	Delete(ctx context.Context, id int) error
	UpdateRight(ctx context.Context, id int, right int) error
	UpdateRightBatch(ctx context.Context, ids []int, right int, userID int) ([]int, error)
	UpdateExerciseProblems(ctx context.Context, id int, exerciseProblems string) error
	UpdateAnswer(ctx context.Context, id int, answer string) error
}

// subjectTopicRepository 题目仓储实现
type subjectTopicRepository struct {
	db *sql.DB
}

// NewSubjectTopicRepository 创建题目仓储实例
func NewSubjectTopicRepository(db *sql.DB) SubjectTopicRepository {
	return &subjectTopicRepository{db: db}
}

// FindAll 根据查询参数获取题目列表，支持分页（PageSize 为 0 时返回全部）
func (r *subjectTopicRepository) FindAll(ctx context.Context, params *model.QueryParams) ([]model.SubjectTopic, error) {
	query := `SELECT DISTINCT st.id, st.exercise_problems, st.answer, st.several, st."right", st.user_id, st.created_at, st.updated_at 
			  FROM topic.subject_topic st`
	args := []any{}
	argIndex := 1

	// 如果按标签筛选，需要 JOIN problem_tag 表
	if params.TagID != nil {
		query += ` JOIN topic.problem_tag pt ON st.id = pt.problem_id`
	}

	query += ` WHERE 1=1`

	if params.TagID != nil {
		query += fmt.Sprintf(" AND pt.tag_id = $%d", argIndex)
		args = append(args, *params.TagID)
		argIndex++
	}

	if params.Several != nil {
		query += fmt.Sprintf(" AND st.several = $%d", argIndex)
		args = append(args, *params.Several)
		argIndex++
	}

	if params.Right != nil {
		query += fmt.Sprintf(` AND st."right" = $%d`, argIndex)
		args = append(args, *params.Right)
		argIndex++
	}

	// 按题目内容关键词模糊搜索，参数化避免 SQL 注入
	if params.Keyword != nil && *params.Keyword != "" {
		query += fmt.Sprintf(" AND st.exercise_problems ILIKE '%%' || $%d || '%%'", argIndex)
		args = append(args, *params.Keyword)
		argIndex++
	}

	if params.StartDate != "" {
		query += fmt.Sprintf(" AND st.created_at >= $%d", argIndex)
		args = append(args, params.StartDate)
		argIndex++
	}

	if params.EndDate != "" {
		query += fmt.Sprintf(" AND st.created_at <= $%d", argIndex)
		args = append(args, params.EndDate+" 23:59:59")
		argIndex++
	}

	// 按上传者用户 ID 过滤
	if params.UserID != nil {
		query += fmt.Sprintf(" AND st.user_id = $%d", argIndex)
		args = append(args, *params.UserID)
		argIndex++
	}

	query += " ORDER BY st.id"

	// 分页：仅当 PageSize > 0 时附加 LIMIT/OFFSET
	if params.PageSize > 0 {
		page := params.Page
		if page < 1 {
			page = 1
		}
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argIndex, argIndex+1)
		args = append(args, params.PageSize, (page-1)*params.PageSize)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询题目列表: %w", err)
	}
	defer rows.Close()

	var topics []model.SubjectTopic
	for rows.Next() {
		var t model.SubjectTopic
		// user_id 列在用户表为空时仍是 nullable，用 NullInt64 兼容
		var userID sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ExerciseProblems, &t.Answer, &t.Several, &t.Right, &userID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("扫描题目数据: %w", err)
		}
		if userID.Valid {
			t.UserID = int(userID.Int64)
		}
		topics = append(topics, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代题目数据: %w", err)
	}

	return topics, nil
}

// Count 返回符合查询条件的题目总数（忽略分页参数）。
// 过滤条件与 FindAll 保持一致，用于分页计算总页数。
func (r *subjectTopicRepository) Count(ctx context.Context, params *model.QueryParams) (int, error) {
	query := `SELECT COUNT(DISTINCT st.id) FROM topic.subject_topic st`
	args := []any{}
	argIndex := 1

	if params.TagID != nil {
		query += ` JOIN topic.problem_tag pt ON st.id = pt.problem_id`
	}

	query += ` WHERE 1=1`

	if params.TagID != nil {
		query += fmt.Sprintf(" AND pt.tag_id = $%d", argIndex)
		args = append(args, *params.TagID)
		argIndex++
	}

	if params.Several != nil {
		query += fmt.Sprintf(" AND st.several = $%d", argIndex)
		args = append(args, *params.Several)
		argIndex++
	}

	if params.Right != nil {
		query += fmt.Sprintf(` AND st."right" = $%d`, argIndex)
		args = append(args, *params.Right)
		argIndex++
	}

	if params.Keyword != nil && *params.Keyword != "" {
		query += fmt.Sprintf(" AND st.exercise_problems ILIKE '%%' || $%d || '%%'", argIndex)
		args = append(args, *params.Keyword)
		argIndex++
	}

	if params.StartDate != "" {
		query += fmt.Sprintf(" AND st.created_at >= $%d", argIndex)
		args = append(args, params.StartDate)
		argIndex++
	}

	if params.EndDate != "" {
		query += fmt.Sprintf(" AND st.created_at <= $%d", argIndex)
		args = append(args, params.EndDate+" 23:59:59")
		argIndex++
	}

	if params.UserID != nil {
		query += fmt.Sprintf(" AND st.user_id = $%d", argIndex)
		args = append(args, *params.UserID)
		argIndex++
	}

	var total int
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("统计题目总数: %w", err)
	}
	return total, nil
}

// FindByID 根据 ID 查询题目，未找到返回 ErrTopicNotFound
func (r *subjectTopicRepository) FindByID(ctx context.Context, id int) (*model.SubjectTopic, error) {
	query := `SELECT id, exercise_problems, answer, several, "right", user_id, created_at, updated_at 
			  FROM topic.subject_topic WHERE id = $1`

	var t model.SubjectTopic
	var userID sql.NullInt64
	err := r.db.QueryRowContext(ctx, query, id).
		Scan(&t.ID, &t.ExerciseProblems, &t.Answer, &t.Several, &t.Right, &userID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrTopicNotFound
		}
		return nil, fmt.Errorf("查询题目: %w", err)
	}
	if userID.Valid {
		t.UserID = int(userID.Int64)
	}
	return &t, nil
}

// Insert 插入新题目
func (r *subjectTopicRepository) Insert(ctx context.Context, topic *model.SubjectTopic) error {
	query := `INSERT INTO topic.subject_topic (exercise_problems, answer, several, "right", user_id) 
			  VALUES ($1, $2, $3, $4, $5)`

	_, err := r.db.ExecContext(ctx, query, topic.ExerciseProblems, topic.Answer, topic.Several, topic.Right, topic.UserID)
	if err != nil {
		return fmt.Errorf("插入题目: %w", err)
	}
	return nil
}

// Delete 删除题目，未找到返回 ErrTopicNotFound
func (r *subjectTopicRepository) Delete(ctx context.Context, id int) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM topic.subject_topic WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("删除题目: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数: %w", err)
	}
	if rows == 0 {
		return model.ErrTopicNotFound
	}
	return nil
}

// UpdateRight 更新题目的正确状态
func (r *subjectTopicRepository) UpdateRight(ctx context.Context, id int, right int) error {
	result, err := r.db.ExecContext(ctx, `UPDATE topic.subject_topic SET "right" = $1 WHERE id = $2`, right, id)
	if err != nil {
		return fmt.Errorf("更新题目状态: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数: %w", err)
	}
	if rows == 0 {
		return model.ErrTopicNotFound
	}
	return nil
}

// UpdateRightBatch 批量更新题目正确状态，仅更新归属指定用户的题目，返回实际更新成功的题目 ID。
// 用 RETURNING id 回传命中行，调用方据此判断哪些 ID 不存在或不属于当前用户。
// 注：WHERE 同时限定 user_id，越权或不存在的 ID 不会进入返回列表（有意为之，防止越权修改他人题目）
func (r *subjectTopicRepository) UpdateRightBatch(ctx context.Context, ids []int, right int, userID int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`UPDATE topic.subject_topic SET "right" = $1 WHERE id = ANY($2) AND user_id = $3 RETURNING id`,
		right, pq.Array(ids), userID,
	)
	if err != nil {
		return nil, fmt.Errorf("批量更新题目状态: %w", err)
	}
	defer rows.Close()

	updated := make([]int, 0, len(ids))
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("扫描更新结果: %w", err)
		}
		updated = append(updated, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("迭代更新结果: %w", err)
	}
	return updated, nil
}
func (r *subjectTopicRepository) UpdateExerciseProblems(ctx context.Context, id int, exerciseProblems string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE topic.subject_topic SET exercise_problems = $1 WHERE id = $2`, exerciseProblems, id)
	if err != nil {
		return fmt.Errorf("更新题目内容: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数: %w", err)
	}
	if rows == 0 {
		return model.ErrTopicNotFound
	}
	return nil
}

// InsertWithTx 在事务中插入题目，返回新 ID
func (r *subjectTopicRepository) InsertWithTx(ctx context.Context, tx *sql.Tx, topic *model.SubjectTopic) (int, error) {
	query := `INSERT INTO topic.subject_topic (exercise_problems, answer, several, "right", user_id) 
			  VALUES ($1, $2, $3, $4, $5) RETURNING id`
	var id int
	err := tx.QueryRowContext(ctx, query, topic.ExerciseProblems, topic.Answer, topic.Several, topic.Right, topic.UserID).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("事务中插入题目: %w", err)
	}
	return id, nil
}

// BeginTx 开启数据库事务
func (r *subjectTopicRepository) BeginTx(ctx context.Context) (*sql.Tx, error) {
	return r.db.BeginTx(ctx, nil)
}

// UpdateAnswer 更新题目答案
func (r *subjectTopicRepository) UpdateAnswer(ctx context.Context, id int, answer string) error {
	result, err := r.db.ExecContext(ctx, `UPDATE topic.subject_topic SET answer = $1 WHERE id = $2`, answer, id)
	if err != nil {
		return fmt.Errorf("更新题目答案: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("获取影响行数: %w", err)
	}
	if rows == 0 {
		return model.ErrTopicNotFound
	}
	return nil
}
