# Implementation Plan

- [x] 1. Write bug condition exploration test
  - **Property 1: Bug Condition** - 题目入库缺失 user_id 关联
  - **CRITICAL**: This test MUST FAIL on unfixed code - failure confirms the bug exists
  - **DO NOT attempt to fix the test or the code when it fails**
  - **NOTE**: This test encodes the expected behavior - it will validate the fix when it passes after implementation
  - **GOAL**: Surface counterexamples that demonstrate the bug exists
  - **Scoped PBT Approach**: Scope the property to concrete failing cases:
    - Case A (入库): 已认证用户（任意 userID > 0）通过 Confirm 入库题目，断言插入记录的 `user_id` 等于认证用户 ID
    - Case B (查询): 传入 `user_id` 参数调用 FindAll，断言返回结果中所有题目的 `user_id` 等于指定值
  - Bug Condition from design: `isBugCondition(input)` — 入库时 `insertedRecord.user_id IS NULL`，查询时 `user_id` 参数被忽略
  - Expected Behavior from design: 入库后 `record.user_id == authenticatedUserID`，查询结果按 `user_id` 过滤
  - 测试文件: 在项目根目录创建 Go 测试文件，使用 `testing/quick` 或表驱动属性测试
  - 验证 `SubjectTopic` 结构体是否有 `UserID` 字段
  - 验证 `InsertWithTx` SQL 是否包含 `user_id`
  - 验证 `QueryParams` 是否有 `UserID` 字段
  - 验证 `/api/confirm` 路由是否经过 `AuthMiddleware`
  - Run test on UNFIXED code
  - **EXPECTED OUTCOME**: Test FAILS (this is correct - it proves the bug exists)
  - Document counterexamples found to understand root cause
  - Mark task complete when test is written, run, and failure is documented
  - _Requirements: 1.1, 1.2, 1.3, 2.1, 2.2, 2.3_

- [x] 2. Write preservation property tests (BEFORE implementing fix)
  - **Property 2: Preservation** - 已有查询过滤功能与操作保持不变
  - **IMPORTANT**: Follow observation-first methodology
  - **Observe on UNFIXED code**:
    - Observe: `FindAll(&QueryParams{Several: &v})` 按题目类型筛选返回正确结果
    - Observe: `FindAll(&QueryParams{Right: &v})` 按正确状态筛选返回正确结果
    - Observe: `FindAll(&QueryParams{TagID: &v})` 按标签筛选返回正确结果
    - Observe: `FindAll(&QueryParams{StartDate: d1, EndDate: d2})` 按日期范围筛选返回正确结果
    - Observe: `Delete(id)` 删除操作正常执行
    - Observe: `UpdateRight(id, right)` 更新状态操作正常执行
    - Observe: `UpdateExerciseProblems(id, content)` 更新内容操作正常执行
    - Observe: 入库时标签关联（`SetProblemTags`）正常工作
  - Write property-based tests:
    - 对于任意不含 `user_id` 的 `QueryParams` 组合，`FindAll` 生成的 SQL WHERE 子句与修复前一致
    - 对于任意有效 ID，`Delete`/`UpdateRight`/`UpdateExerciseProblems` 行为不变
    - 对于任意入库请求含标签 ID 列表，标签关联事务正常完成
  - Preservation Requirements from design: 按标签、类型、状态、日期筛选不变；删除、更新操作不变；标签关联不变；迁移后数据完整
  - Verify tests PASS on UNFIXED code
  - **EXPECTED OUTCOME**: Tests PASS (this confirms baseline behavior to preserve)
  - Mark task complete when tests are written, run, and passing on unfixed code
  - _Requirements: 3.1, 3.2, 3.3, 3.4, 3.5_

- [x] 3. Fix for 题目-用户关联缺失

  - [x] 3.1 数据模型层：添加 UserID 字段
    - 在 `model/subject_topic.go` 的 `SubjectTopic` 结构体中添加 `UserID int` 字段（`json:"user_id"`）
    - 在 `model/subject_topic.go` 的 `QueryParams` 结构体中添加 `UserID *int` 字段
    - _Bug_Condition: isBugCondition(input) — SubjectTopic 无 UserID 字段，QueryParams 无 UserID 字段_
    - _Expected_Behavior: SubjectTopic.UserID 承载用户关联，QueryParams.UserID 支持按用户过滤_
    - _Preservation: 已有字段和 JSON 序列化不受影响_
    - _Requirements: 2.1, 2.2, 2.3_

  - [x] 3.2 数据库迁移：三步迁移添加 user_id 列
    - 在 `config/config.go` 中新增 `migrateSubjectTopicUserID(db)` 函数
    - Step 1: `ALTER TABLE topic.subject_topic ADD COLUMN IF NOT EXISTS user_id INTEGER`（nullable）
    - Step 2: `UPDATE topic.subject_topic SET user_id = (SELECT id FROM topic."user" LIMIT 1) WHERE user_id IS NULL`
    - Step 3: `ALTER TABLE topic.subject_topic ALTER COLUMN user_id SET NOT NULL`
    - Step 4: `ALTER TABLE topic.subject_topic ADD CONSTRAINT IF NOT EXISTS fk_subject_topic_user FOREIGN KEY (user_id) REFERENCES topic."user"(id)`
    - Step 5: `CREATE INDEX IF NOT EXISTS idx_subject_topic_user_id ON topic.subject_topic(user_id)`
    - 在 `InitDB` 中调用 `migrateSubjectTopicUserID(db)`（在 `initUserTables` 之后）
    - _Bug_Condition: isBugCondition — 表中不存在 user_id 列_
    - _Expected_Behavior: 迁移后 user_id 列存在、NOT NULL、有外键和索引，已有数据 user_id 被回填_
    - _Preservation: 已有题目数据条数和内容不变，仅新增 user_id 列_
    - _Requirements: 2.3, 2.4, 3.5_

  - [x] 3.3 仓储层：INSERT/SELECT 包含 user_id
    - 修改 `repository/subject_topic_repository.go` 中 `Insert` 方法的 SQL，加入 `user_id` 列和参数
    - 修改 `InsertWithTx` 方法的 SQL，加入 `user_id` 列和参数
    - 修改 `FindAll` 方法的 SELECT 列表加入 `st.user_id`，Scan 读取 `UserID` 字段
    - 修改 `FindByID` 方法的 SELECT 列表加入 `user_id`，Scan 读取 `UserID` 字段
    - 在 `FindAll` 中当 `params.UserID != nil` 时添加 `AND st.user_id = $N` WHERE 条件
    - _Bug_Condition: isBugCondition — INSERT 不写入 user_id，SELECT 不读取/过滤 user_id_
    - _Expected_Behavior: INSERT 包含 user_id，SELECT 读取 user_id，FindAll 支持 user_id 过滤_
    - _Preservation: 已有的标签 JOIN、several/right/date 过滤逻辑不变_
    - _Requirements: 2.1, 2.2, 2.3, 3.1_

  - [x] 3.4 Handler 层：Confirm 提取 user_id 并校验认证
    - 在 `handler/upload_handler.go` 的 `Confirm` 方法中，从 `r.Context()` 提取 `ContextKeyUserID` 获取当前用户 ID
    - 如果 context 中没有 user_id（未认证），返回 401 Unauthorized
    - 将提取的 user_id 设置到 `topic.UserID`
    - _Bug_Condition: isBugCondition — Confirm 未从 context 提取 user_id_
    - _Expected_Behavior: Confirm 从认证 context 提取 user_id 并设置到 SubjectTopic_
    - _Preservation: 标签关联逻辑、请求体解析、事务流程不变_
    - _Requirements: 2.1, 3.4_

  - [x] 3.5 Handler 层：parseQueryParams 解析 user_id 参数
    - 在 `handler/subject_topic_handler.go` 的 `parseQueryParams` 中解析 URL 查询参数 `user_id`
    - 将解析结果设置到 `params.UserID`
    - _Bug_Condition: isBugCondition — parseQueryParams 不解析 user_id_
    - _Expected_Behavior: user_id 查询参数被正确解析到 QueryParams.UserID_
    - _Preservation: 已有的 several/right/tag/date 参数解析不变_
    - _Requirements: 2.2, 3.1_

  - [x] 3.6 路由层：/api/confirm 添加 AuthMiddleware
    - 在 `main.go` 中将 `/api/confirm` 路由包裹 `handler.AuthMiddleware([]byte(cfg.JWTSecret), ...)`
    - 确保 Confirm 方法执行时 context 中已有用户信息
    - _Bug_Condition: isBugCondition — /api/confirm 路由未经过 AuthMiddleware_
    - _Expected_Behavior: /api/confirm 请求必须携带有效 JWT，context 中注入 userID_
    - _Preservation: 其他路由的认证配置不变_
    - _Requirements: 2.1_

  - [x] 3.7 Verify bug condition exploration test now passes
    - **Property 1: Expected Behavior** - 题目入库正确关联用户
    - **IMPORTANT**: Re-run the SAME test from task 1 - do NOT write a new test
    - The test from task 1 encodes the expected behavior
    - When this test passes, it confirms the expected behavior is satisfied
    - Run bug condition exploration test from step 1
    - **EXPECTED OUTCOME**: Test PASSES (confirms bug is fixed)
    - _Requirements: 2.1, 2.2, 2.3_

  - [x] 3.8 Verify preservation tests still pass
    - **Property 2: Preservation** - 已有查询过滤功能与操作保持不变
    - **IMPORTANT**: Re-run the SAME tests from task 2 - do NOT write new tests
    - Run preservation property tests from step 2
    - **EXPECTED OUTCOME**: Tests PASS (confirms no regressions)
    - Confirm all tests still pass after fix (no regressions)

- [x] 4. Checkpoint - Ensure all tests pass
  - 运行所有测试（exploration + preservation），确保全部通过
  - 确认修复覆盖设计文档中的全部 10 项变更
  - 确认 Property 1（入库 user_id 正确写入）和 Property 2（按用户过滤查询正确）通过
  - 确认 Property 3（已有查询过滤功能不变）和 Property 4（数据迁移完整性）通过
  - 如有问题，询问用户
