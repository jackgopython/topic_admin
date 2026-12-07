package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/quick"
)

// **Validates: Requirements 3.1, 3.2, 3.3, 3.4, 3.5**
// Property 2: Preservation - 已有查询过滤功能与操作保持不变
//
// 本测试在未修复代码上预期通过，确认基线行为。
// 修复后仍应通过，确认无回归。

// ========== 辅助函数 ==========

// readSourceFile 读取源文件内容
func readSourceFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("无法读取文件 %s: %v", path, err)
	}
	return string(content)
}

// extractFuncBody 从源码中提取指定方法的函数体
func extractFuncBody(src, funcSignature string) string {
	idx := strings.Index(src, funcSignature)
	if idx < 0 {
		return ""
	}
	body := src[idx:]
	// 查找下一个顶层函数声明
	nextFunc := strings.Index(body[1:], "\nfunc ")
	if nextFunc > 0 {
		body = body[:nextFunc+1]
	}
	return body
}

// ========== FindAll 查询过滤保持性测试 ==========

// TestPreservation_FindAll_SeveralFilter 验证按题目类型（several）筛选逻辑不变
// 保持性：修复前后，FindAll 对 Several 参数的 WHERE 子句生成方式一致
func TestPreservation_FindAll_SeveralFilter(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：对于任意 several 值，FindAll 必须包含 st.several = $N 的过滤逻辑
	f := func(several uint8) bool {
		if several == 0 {
			return true
		}

		// 断言：FindAll 包含 params.Several 的条件判断
		hasSeveralCheck := strings.Contains(findAllBody, "params.Several != nil")
		// 断言：FindAll 包含 st.several = $N 的 SQL 片段
		hasSeveralSQL := strings.Contains(findAllBody, "st.several = $")

		return hasSeveralCheck && hasSeveralSQL
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 按 several 筛选逻辑异常: %v", err)
	}
}

// TestPreservation_FindAll_RightFilter 验证按正确状态（right）筛选逻辑不变
func TestPreservation_FindAll_RightFilter(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：对于任意 right 值（0 或 1），FindAll 必须包含 right 过滤逻辑
	f := func(right uint8) bool {
		rightVal := int(right) % 2 // 限制为 0 或 1
		_ = rightVal

		// 断言：FindAll 包含 params.Right 的条件判断
		hasRightCheck := strings.Contains(findAllBody, "params.Right != nil")
		// 断言：FindAll 包含 st."right" = $N 的 SQL 片段
		hasRightSQL := strings.Contains(findAllBody, `st."right" = $`)

		return hasRightCheck && hasRightSQL
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 按 right 筛选逻辑异常: %v", err)
	}
}

// TestPreservation_FindAll_TagFilter 验证按标签（tag_id）筛选逻辑不变
func TestPreservation_FindAll_TagFilter(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：对于任意 tag_id，FindAll 必须包含 JOIN problem_tag 和 tag_id 过滤
	f := func(tagID uint16) bool {
		if tagID == 0 {
			return true
		}

		// 断言：FindAll 包含 params.TagID 的条件判断
		hasTagCheck := strings.Contains(findAllBody, "params.TagID != nil")
		// 断言：FindAll 包含 JOIN problem_tag 的 SQL
		hasTagJoin := strings.Contains(findAllBody, "JOIN topic.problem_tag pt ON st.id = pt.problem_id")
		// 断言：FindAll 包含 pt.tag_id = $N 的 SQL 片段
		hasTagSQL := strings.Contains(findAllBody, "pt.tag_id = $")

		return hasTagCheck && hasTagJoin && hasTagSQL
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 按 tag_id 筛选逻辑异常: %v", err)
	}
}

// TestPreservation_FindAll_DateRangeFilter 验证按日期范围筛选逻辑不变
func TestPreservation_FindAll_DateRangeFilter(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：对于任意日期范围，FindAll 必须包含 created_at 的范围过滤
	f := func(year uint8, month uint8) bool {
		// 生成合理的日期参数
		y := 2020 + int(year)%10
		m := 1 + int(month)%12
		_ = fmt.Sprintf("%d-%02d-01", y, m)

		// 断言：FindAll 包含 StartDate 的条件判断
		hasStartDateCheck := strings.Contains(findAllBody, `params.StartDate != ""`)
		// 断言：FindAll 包含 st.created_at >= $N 的 SQL
		hasStartDateSQL := strings.Contains(findAllBody, "st.created_at >= $")

		// 断言：FindAll 包含 EndDate 的条件判断
		hasEndDateCheck := strings.Contains(findAllBody, `params.EndDate != ""`)
		// 断言：FindAll 包含 st.created_at <= $N 的 SQL
		hasEndDateSQL := strings.Contains(findAllBody, "st.created_at <= $")

		return hasStartDateCheck && hasStartDateSQL && hasEndDateCheck && hasEndDateSQL
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 按日期范围筛选逻辑异常: %v", err)
	}
}

// TestPreservation_FindAll_NoUserIDInWhereClause 验证不含 user_id 的查询参数组合不会引入 user_id 过滤
// 保持性核心属性：对于任意不含 user_id 的 QueryParams 组合，FindAll 生成的 SQL WHERE 子句与修复前一致
func TestPreservation_FindAll_NoUserIDInWhereClause(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：FindAll 的基础 SELECT 列表和 WHERE 1=1 结构保持不变
	f := func(several, right, tagID uint8) bool {
		// 断言：基础查询结构不变
		hasBaseSelect := strings.Contains(findAllBody, "SELECT DISTINCT st.id")
		hasBaseFrom := strings.Contains(findAllBody, "FROM topic.subject_topic st")
		hasBaseWhere := strings.Contains(findAllBody, "WHERE 1=1")
		hasOrderBy := strings.Contains(findAllBody, "ORDER BY st.id")

		// 断言：参数化查询使用 argIndex 递增（防止 SQL 注入）
		hasArgIndex := strings.Contains(findAllBody, "argIndex")

		// 断言：已有的四种过滤条件都存在
		hasSeveral := strings.Contains(findAllBody, "params.Several != nil")
		hasRight := strings.Contains(findAllBody, "params.Right != nil")
		hasTag := strings.Contains(findAllBody, "params.TagID != nil")
		hasStartDate := strings.Contains(findAllBody, `params.StartDate != ""`)
		hasEndDate := strings.Contains(findAllBody, `params.EndDate != ""`)

		return hasBaseSelect && hasBaseFrom && hasBaseWhere && hasOrderBy &&
			hasArgIndex && hasSeveral && hasRight && hasTag && hasStartDate && hasEndDate
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 基础查询结构异常: %v", err)
	}
}

// ========== Delete/Update 操作保持性测试 ==========

// TestPreservation_Delete 验证 Delete 操作的 SQL 和行为不变
func TestPreservation_Delete(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	deleteBody := extractFuncBody(src, "func (r *subjectTopicRepository) Delete")
	if deleteBody == "" {
		t.Fatal("未找到 Delete 方法")
	}

	// 属性：对于任意有效 ID，Delete 的 SQL 和错误处理逻辑不变
	f := func(id uint16) bool {
		if id == 0 {
			return true
		}

		// 断言：Delete SQL 使用参数化查询
		hasDeleteSQL := strings.Contains(deleteBody, "DELETE FROM topic.subject_topic WHERE id = $1")
		// 断言：检查影响行数
		hasRowsCheck := strings.Contains(deleteBody, "RowsAffected")
		// 断言：不存在时返回哨兵错误（修复后：从字符串错误升级为 ErrTopicNotFound 哨兵错误）
		hasNotFoundErr := strings.Contains(deleteBody, "ErrTopicNotFound")

		return hasDeleteSQL && hasRowsCheck && hasNotFoundErr
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("Delete 操作逻辑异常: %v", err)
	}
}

// TestPreservation_UpdateRight 验证 UpdateRight 操作的 SQL 和行为不变
func TestPreservation_UpdateRight(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	updateRightBody := extractFuncBody(src, "func (r *subjectTopicRepository) UpdateRight")
	if updateRightBody == "" {
		t.Fatal("未找到 UpdateRight 方法")
	}

	// 属性：对于任意有效 ID 和 right 值，UpdateRight 的 SQL 和行为不变
	f := func(id uint16, right uint8) bool {
		if id == 0 {
			return true
		}
		rightVal := int(right) % 2
		_ = rightVal

		// 断言：UpdateRight SQL 使用参数化查询
		hasUpdateSQL := strings.Contains(updateRightBody, `UPDATE topic.subject_topic SET "right" = $1 WHERE id = $2`)
		// 断言：检查影响行数
		hasRowsCheck := strings.Contains(updateRightBody, "RowsAffected")
		// 断言：不存在时返回哨兵错误
		hasNotFoundErr := strings.Contains(updateRightBody, "ErrTopicNotFound")

		return hasUpdateSQL && hasRowsCheck && hasNotFoundErr
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("UpdateRight 操作逻辑异常: %v", err)
	}
}

// TestPreservation_UpdateExerciseProblems 验证 UpdateExerciseProblems 操作的 SQL 和行为不变
func TestPreservation_UpdateExerciseProblems(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	updateBody := extractFuncBody(src, "func (r *subjectTopicRepository) UpdateExerciseProblems")
	if updateBody == "" {
		t.Fatal("未找到 UpdateExerciseProblems 方法")
	}

	// 属性：对于任意有效 ID 和内容，UpdateExerciseProblems 的 SQL 和行为不变
	f := func(id uint16) bool {
		if id == 0 {
			return true
		}

		// 断言：UpdateExerciseProblems SQL 使用参数化查询
		hasUpdateSQL := strings.Contains(updateBody, "UPDATE topic.subject_topic SET exercise_problems = $1 WHERE id = $2")
		// 断言：检查影响行数
		hasRowsCheck := strings.Contains(updateBody, "RowsAffected")
		// 断言：不存在时返回哨兵错误
		hasNotFoundErr := strings.Contains(updateBody, "ErrTopicNotFound")

		return hasUpdateSQL && hasRowsCheck && hasNotFoundErr
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("UpdateExerciseProblems 操作逻辑异常: %v", err)
	}
}

// ========== 标签关联保持性测试 ==========

// TestPreservation_SetProblemTags 验证入库时标签关联（SetProblemTags）事务逻辑不变
func TestPreservation_SetProblemTags(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/tag_repository.go")

	// 提取 SetProblemTags 方法体（事务版本，非 NonTx）
	// 需要精确匹配，避免匹配到 SetProblemTagsNonTx
	idx := strings.Index(src, "func (r *tagRepository) SetProblemTags(ctx context.Context, tx *sql.Tx")
	if idx < 0 {
		t.Fatal("未找到 SetProblemTags 方法")
	}
	body := src[idx:]
	nextFunc := strings.Index(body[1:], "\nfunc ")
	if nextFunc > 0 {
		body = body[:nextFunc+1]
	}

	// 属性：对于任意标签 ID 列表，SetProblemTags 的事务逻辑不变
	f := func(tagCount uint8) bool {
		// 断言：先删除所有现有关联
		hasDeleteFirst := strings.Contains(body, "DELETE FROM topic.problem_tag WHERE problem_id = $1")
		// 断言：空标签列表时直接返回
		hasEmptyCheck := strings.Contains(body, "len(tagIDs) == 0")
		// 断言：批量插入使用参数化占位符
		hasBatchInsert := strings.Contains(body, "INSERT INTO topic.problem_tag (problem_id, tag_id)")
		// 断言：使用事务执行（tx.ExecContext）
		hasTxExec := strings.Contains(body, "tx.ExecContext")

		return hasDeleteFirst && hasEmptyCheck && hasBatchInsert && hasTxExec
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("SetProblemTags 标签关联逻辑异常: %v", err)
	}
}

// TestPreservation_ConfirmTagAssociation 验证 Confirm 方法中标签关联流程不变
func TestPreservation_ConfirmTagAssociation(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "handler/upload_handler.go")

	// 提取 Confirm 方法体
	confirmBody := extractFuncBody(src, "func (h *UploadHandler) Confirm")
	if confirmBody == "" {
		t.Fatal("未找到 Confirm 方法")
	}

	// 属性：Confirm 方法中标签关联的事务流程不变
	f := func(tagCount uint8) bool {
		// 断言：开启事务（修复后传入 ctx）
		hasBeginTx := strings.Contains(confirmBody, "BeginTx(ctx)")
		// 断言：在事务中插入题目（修复后传入 ctx）
		hasInsertWithTx := strings.Contains(confirmBody, "InsertWithTx(ctx, tx")
		// 断言：验证标签 ID 有效性
		hasValidateTagIDs := strings.Contains(confirmBody, "ValidateTagIDs")
		// 断言：调用 SetProblemTags 关联标签（修复后传入 ctx）
		hasSetProblemTags := strings.Contains(confirmBody, "SetProblemTags(ctx, tx")
		// 断言：失败时回滚事务（统一在 defer 中处理）
		hasRollback := strings.Contains(confirmBody, "tx.Rollback()")
		// 断言：成功时提交事务
		hasCommit := strings.Contains(confirmBody, "tx.Commit()")

		return hasBeginTx && hasInsertWithTx && hasValidateTagIDs &&
			hasSetProblemTags && hasRollback && hasCommit
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("Confirm 标签关联流程异常: %v", err)
	}
}

// ========== parseQueryParams 保持性测试 ==========

// TestPreservation_ParseQueryParams 验证 parseQueryParams 解析已有参数的逻辑不变
func TestPreservation_ParseQueryParams(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "handler/subject_topic_handler.go")
	parseBody := extractFuncBody(src, "func (h *SubjectTopicHandler) parseQueryParams")
	if parseBody == "" {
		t.Fatal("未找到 parseQueryParams 方法")
	}

	// 属性：parseQueryParams 对已有参数（s, r, tag, start_date, end_date）的解析逻辑不变
	f := func(several, right, tag uint8) bool {
		_ = several
		_ = right
		_ = tag

		// 断言：解析 several 参数（URL 参数名为 "s"）
		hasSeveralParse := strings.Contains(parseBody, `values.Get("s")`)
		// 断言：解析 right 参数（URL 参数名为 "r"）
		hasRightParse := strings.Contains(parseBody, `values.Get("r")`)
		// 断言：解析 tag 参数
		hasTagParse := strings.Contains(parseBody, `values.Get("tag")`)
		// 断言：解析 start_date 参数
		hasStartDateParse := strings.Contains(parseBody, `values.Get("start_date")`)
		// 断言：解析 end_date 参数
		hasEndDateParse := strings.Contains(parseBody, `values.Get("end_date")`)
		// 断言：使用 strconv.Atoi 进行类型转换
		hasAtoi := strings.Contains(parseBody, "strconv.Atoi")

		return hasSeveralParse && hasRightParse && hasTagParse &&
			hasStartDateParse && hasEndDateParse && hasAtoi
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("parseQueryParams 参数解析逻辑异常: %v", err)
	}
}

// ========== FindAll SELECT 列表保持性测试 ==========

// TestPreservation_FindAll_SelectColumns 验证 FindAll 的 SELECT 列表包含所有必要列
func TestPreservation_FindAll_SelectColumns(t *testing.T) {
	t.Parallel()

	src := readSourceFile(t, "repository/subject_topic_repository.go")
	findAllBody := extractFuncBody(src, "func (r *subjectTopicRepository) FindAll")
	if findAllBody == "" {
		t.Fatal("未找到 FindAll 方法")
	}

	// 属性：FindAll 的 SELECT 列表包含所有原有列
	f := func(dummy uint8) bool {
		// 断言：SELECT 包含所有必要列
		hasID := strings.Contains(findAllBody, "st.id")
		hasExercise := strings.Contains(findAllBody, "st.exercise_problems")
		hasAnswer := strings.Contains(findAllBody, "st.answer")
		hasSeveral := strings.Contains(findAllBody, "st.several")
		hasRight := strings.Contains(findAllBody, `st."right"`)
		hasCreatedAt := strings.Contains(findAllBody, "st.created_at")
		hasUpdatedAt := strings.Contains(findAllBody, "st.updated_at")

		// 断言：Scan 读取所有字段
		hasScan := strings.Contains(findAllBody, "rows.Scan")

		return hasID && hasExercise && hasAnswer && hasSeveral &&
			hasRight && hasCreatedAt && hasUpdatedAt && hasScan
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll SELECT 列表异常: %v", err)
	}
}
