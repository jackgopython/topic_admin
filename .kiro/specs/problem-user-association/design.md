# 题目-用户关联缺失 Bugfix 设计

## 概述

`topic.subject_topic` 表缺少 `user_id` 字段，导致题目与用户之间没有关联关系。本次修复将通过安全的三步迁移策略（添加 nullable 列 → 回填已有数据 → 设为 NOT NULL）为表添加 `user_id` 外键列，同时修改题目入库流程从认证 context 提取 `user_id`，并在查询接口支持按 `user_id` 过滤。

## 术语表

- **Bug_Condition (C)**: 题目入库或查询时缺少 `user_id` 关联——INSERT 不写入 `user_id`，SELECT 不支持按 `user_id` 过滤
- **Property (P)**: 入库时 `user_id` 正确写入，查询时支持按 `user_id` 过滤且结果准确
- **Preservation**: 已有的标签筛选、类型筛选、状态筛选、日期筛选、删除、更新、OCR 上传等功能不受影响
- **SubjectTopic**: `model/subject_topic.go` 中的题目模型结构体
- **SubjectTopicRepository**: `repository/subject_topic_repository.go` 中的题目仓储接口及实现
- **UploadHandler.Confirm**: `handler/upload_handler.go` 中处理题目入库确认的方法
- **AuthMiddleware**: `handler/auth_middleware.go` 中的 JWT 认证中间件，将 `userID` 注入请求 context
- **ContextKeyUserID**: `handler/user_handler.go` 中定义的 context key，用于从请求中提取当前用户 ID

## Bug 详情

### Bug 条件

当已认证用户通过 `/api/confirm` 入库题目时，`UploadHandler.Confirm` 方法构造 `SubjectTopic` 对象并调用 `InsertWithTx`，但整个流程中从未从请求 context 提取 `user_id`，INSERT 语句也不包含 `user_id` 列。同时，`FindAll` 查询方法不支持按 `user_id` 过滤，`QueryParams` 结构体中也没有 `UserID` 字段。

**形式化规约：**
```
FUNCTION isBugCondition(input)
  INPUT: input 为一次题目入库请求或题目查询请求
  OUTPUT: boolean

  IF input.type == "confirm" THEN
    RETURN input.user 已认证
           AND input.topic 数据合法
           AND insertedRecord.user_id IS NULL
  END IF

  IF input.type == "query" THEN
    RETURN input.userID 参数已提供
           AND 查询结果未按 user_id 过滤
  END IF

  RETURN FALSE
END FUNCTION
```

### 示例

- 用户 A（id=1）通过 `/api/confirm` 入库一道题目 → 数据库中该题目的 `user_id` 为 NULL（实际应为 1）
- 用户 A 请求 `/api/problems?user_id=1` → 系统忽略 `user_id` 参数，返回所有用户的全部题目（实际应只返回用户 A 的题目）
- 查看 `topic.subject_topic` 表结构 → 不存在 `user_id` 列（实际应存在且为 NOT NULL 外键）
- 尝试直接添加 NOT NULL 的 `user_id` 列 → 已有数据因缺少默认值导致迁移失败（实际应通过三步迁移安全完成）

## 期望行为

### 保持性要求

**不变行为：**
- 按标签（`tag_id`）、题目类型（`several`）、正确状态（`right`）、日期范围筛选题目必须继续正常工作
- 通过 `/api/upload` 上传图片进行 OCR 识别的流程不受影响
- 对已有题目的删除（`Delete`）、更新正确状态（`UpdateRight`）、更新题目内容（`UpdateExerciseProblems`）操作继续正常执行
- 入库题目时的标签关联功能（事务中调用 `SetProblemTags`）不受影响
- 迁移完成后，所有已有题目数据条数和内容与迁移前一致

**范围：**
所有不涉及 `user_id` 写入或 `user_id` 过滤的操作应完全不受本次修复影响。包括：
- 鼠标点击、页面导航等前端交互
- OCR 图片上传和清洁流程
- 标签 CRUD 操作
- 用户注册、登录、修改密码等用户模块操作

## 假设的根因

基于代码分析，最可能的原因如下：

1. **模型层缺失字段**: `model.SubjectTopic` 结构体没有 `UserID` 字段，导致无法承载用户关联信息

2. **数据库表缺失列**: `topic.subject_topic` 表的 DDL 中没有 `user_id` 列，`config.go` 的初始化脚本也未创建该列

3. **入库流程未提取 user_id**: `UploadHandler.Confirm` 方法没有从 `r.Context().Value(ContextKeyUserID)` 提取当前用户 ID，构造 `SubjectTopic` 时未设置 `UserID`

4. **仓储层 SQL 未包含 user_id**: `InsertWithTx` 的 INSERT 语句和 `FindAll` 的 SELECT 语句都不涉及 `user_id` 列

5. **查询参数缺失**: `model.QueryParams` 没有 `UserID` 字段，`parseQueryParams` 不解析 `user_id` 查询参数

6. **路由未加认证中间件**: `/api/confirm` 路由未经过 `AuthMiddleware`，导致即使添加了 user_id 提取逻辑，context 中也没有用户信息

## 正确性属性

Property 1: Bug 条件 - 题目入库关联用户

_对于任意_ 已认证用户通过 `/api/confirm` 提交的合法题目入库请求，修复后的 `Confirm` 方法 SHALL 从请求 context 中提取当前用户 ID，并将其作为 `user_id` 写入 `topic.subject_topic` 表，使得插入后的记录 `user_id` 等于认证用户的 ID。

**验证: 需求 2.1, 2.3**

Property 2: Bug 条件 - 按用户过滤查询

_对于任意_ 包含 `user_id` 查询参数的题目列表请求，修复后的 `FindAll` 方法 SHALL 在 SQL WHERE 子句中添加 `user_id` 过滤条件，返回的所有题目的 `user_id` 都等于指定值。

**验证: 需求 2.2**

Property 3: Preservation - 已有查询过滤功能

_对于任意_ 不包含 `user_id` 参数的题目查询请求（按标签、类型、状态、日期筛选），修复后的 `FindAll` 方法 SHALL 产生与修复前完全相同的查询结果，保持所有已有筛选功能不变。

**验证: 需求 3.1, 3.3**

Property 4: Preservation - 数据迁移完整性

_对于任意_ 迁移前已存在的题目记录，迁移完成后该记录 SHALL 保留所有原有字段值不变，且 `user_id` 被正确设置为系统中已有唯一用户的 ID，总记录数与迁移前一致。

**验证: 需求 2.4, 3.5**

## 修复实现

### 所需变更

假设根因分析正确：

**文件**: `model/subject_topic.go`

**结构体**: `SubjectTopic`, `QueryParams`

**具体变更**:
1. **添加 UserID 字段**: 在 `SubjectTopic` 结构体中添加 `UserID int` 字段（`json:"user_id"`）
2. **添加查询参数**: 在 `QueryParams` 结构体中添加 `UserID *int` 字段，用于按用户过滤

---

**文件**: `config/config.go`

**函数**: `InitDB` 流程（新增迁移函数）

**具体变更**:
3. **三步迁移**: 新增 `migrateSubjectTopicUserID(db)` 函数，执行：
   - `ALTER TABLE topic.subject_topic ADD COLUMN IF NOT EXISTS user_id INTEGER` （nullable）
   - `UPDATE topic.subject_topic SET user_id = (SELECT id FROM topic."user" LIMIT 1) WHERE user_id IS NULL`
   - `ALTER TABLE topic.subject_topic ALTER COLUMN user_id SET NOT NULL`
   - `ALTER TABLE topic.subject_topic ADD CONSTRAINT IF NOT EXISTS fk_subject_topic_user FOREIGN KEY (user_id) REFERENCES topic."user"(id)`
   - `CREATE INDEX IF NOT EXISTS idx_subject_topic_user_id ON topic.subject_topic(user_id)`

---

**文件**: `repository/subject_topic_repository.go`

**函数**: `InsertWithTx`, `Insert`, `FindAll`, `FindByID`

**具体变更**:
4. **INSERT 包含 user_id**: 修改 `InsertWithTx` 和 `Insert` 的 SQL，在 INSERT 语句中加入 `user_id` 列和对应参数
5. **SELECT 包含 user_id**: 修改 `FindAll` 和 `FindByID` 的 SELECT 列表，加入 `st.user_id`，Scan 时读取该字段
6. **WHERE 支持 user_id 过滤**: 在 `FindAll` 中，当 `params.UserID != nil` 时添加 `AND st.user_id = $N` 条件

---

**文件**: `handler/upload_handler.go`

**函数**: `Confirm`

**具体变更**:
7. **提取 user_id**: 在 `Confirm` 方法中，从 `r.Context().Value(handler.ContextKeyUserID)` 提取当前用户 ID，设置到 `topic.UserID`
8. **认证校验**: 如果 context 中没有 user_id（未认证），返回 401 错误

---

**文件**: `handler/subject_topic_handler.go`

**函数**: `parseQueryParams`

**具体变更**:
9. **解析 user_id 参数**: 在 `parseQueryParams` 中解析 URL 查询参数 `user_id`，设置到 `params.UserID`

---

**文件**: `main.go`

**路由注册**

**具体变更**:
10. **添加认证中间件**: 将 `/api/confirm` 路由包裹 `AuthMiddleware`，确保 context 中有用户信息

## 测试策略

### 验证方法

测试策略分两阶段：首先在未修复代码上暴露反例证明 bug 存在，然后验证修复后的正确性和保持性。

### 探索性 Bug 条件检查

**目标**: 在实施修复前暴露反例，确认或否定根因分析。如果否定，需要重新假设。

**测试计划**: 编写测试模拟已认证用户的题目入库请求，检查数据库中新记录是否包含 `user_id`。在未修复代码上运行以观察失败。

**测试用例**:
1. **入库缺失 user_id 测试**: 模拟已认证用户调用 Confirm，检查插入的记录是否有 user_id（未修复代码将失败）
2. **查询过滤测试**: 传入 `user_id` 参数调用 FindAll，检查结果是否按用户过滤（未修复代码将失败）
3. **表结构测试**: 查询 `information_schema.columns` 检查 `user_id` 列是否存在（未修复代码将失败）
4. **路由认证测试**: 检查 `/api/confirm` 是否经过 AuthMiddleware（未修复代码可能失败）

**预期反例**:
- INSERT 语句不包含 `user_id`，插入后记录的 `user_id` 为 NULL 或列不存在
- 可能原因：模型缺字段、SQL 缺列、handler 未提取 context

### 修复检查

**目标**: 验证对于所有满足 bug 条件的输入，修复后的函数产生期望行为。

**伪代码:**
```
FOR ALL input WHERE isBugCondition(input) DO
  IF input.type == "confirm" THEN
    result := Confirm_fixed(input)
    ASSERT result.record.user_id == input.authenticatedUserID
  END IF
  IF input.type == "query" THEN
    results := FindAll_fixed(input.params)
    FOR EACH topic IN results DO
      ASSERT topic.user_id == input.params.UserID
    END FOR
  END IF
END FOR
```

### 保持性检查

**目标**: 验证对于所有不满足 bug 条件的输入，修复后的函数产生与原函数相同的结果。

**伪代码:**
```
FOR ALL input WHERE NOT isBugCondition(input) DO
  ASSERT FindAll_original(input) == FindAll_fixed(input)
  ASSERT Delete_original(input) == Delete_fixed(input)
  ASSERT UpdateRight_original(input) == UpdateRight_fixed(input)
END FOR
```

**测试方法**: 推荐使用属性测试进行保持性检查，因为：
- 自动生成大量测试用例覆盖输入域
- 捕获手动单元测试可能遗漏的边界情况
- 对所有非 bug 输入的行为不变性提供强保证

**测试计划**: 先在未修复代码上观察非 bug 输入（标签筛选、类型筛选等）的行为，然后编写属性测试捕获该行为。

**测试用例**:
1. **标签筛选保持性**: 观察未修复代码上按 tag_id 筛选的结果，验证修复后结果一致
2. **类型/状态筛选保持性**: 观察未修复代码上按 several/right 筛选的结果，验证修复后结果一致
3. **删除/更新保持性**: 验证修复后删除和更新操作仍然正常执行
4. **标签关联保持性**: 验证修复后入库时标签关联功能不受影响

### 单元测试

- 测试 `SubjectTopic` 结构体包含 `UserID` 字段且 JSON 序列化正确
- 测试 `InsertWithTx` SQL 包含 `user_id` 参数
- 测试 `FindAll` 在有/无 `user_id` 参数时的查询行为
- 测试 `Confirm` 方法在有/无认证 context 时的行为
- 测试迁移脚本的幂等性（多次执行不报错）

### 属性测试

- 生成随机的已认证用户 ID 和题目数据，验证入库后 `user_id` 正确
- 生成随机的查询参数组合（含/不含 `user_id`），验证过滤结果正确性
- 生成随机的非 bug 输入（标签筛选、类型筛选），验证修复前后结果一致

### 集成测试

- 完整流程测试：认证 → 入库题目 → 按 user_id 查询 → 验证结果
- 迁移测试：已有数据 → 执行迁移 → 验证所有记录 user_id 正确
- 混合查询测试：同时使用 user_id 和其他筛选条件查询
