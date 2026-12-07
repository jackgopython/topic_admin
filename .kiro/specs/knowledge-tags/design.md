# 知识点标签功能 - 设计文档

## 概述

本设计文档描述数学错题管理系统（`topic_admin`）新增"知识点标签"功能的技术方案。该功能在现有按年级分类的基础上，引入知识点标签维度（如"分数运算"、"几何面积"），支持多对多关联、按标签筛选、薄弱知识点统计等能力。

设计遵循现有项目的分层架构（config / handler / model / repository），使用 Go 标准库 `net/http` 路由、PostgreSQL `topic` schema 存储、原生 HTML + JavaScript 前端。

### 设计决策

1. **标签与题目多对多关联**：使用独立关联表 `problem_tag`，而非在题目表中嵌入 JSON 数组。理由：关系型查询更高效，支持按标签筛选和统计聚合。
2. **外键级联删除**：`problem_tag` 表对 `problem_id` 和 `tag_id` 均设置 `ON DELETE CASCADE`，确保删除题目或标签时自动清理关联记录，避免孤儿数据。
3. **全量替换策略**：更新题目标签时采用"先删后插"（DELETE + INSERT）而非差量更新。理由：实现简单，关联表数据量小，性能影响可忽略。
4. **事务保障**：题目入库与标签关联在同一事务中执行，标签关联失败时题目仍保留（需求 4.4）。
5. **复用现有模式**：Tag_Handler 复用现有的 `respondJSON`、`decodeJSON` 等工具函数，保持代码风格一致。

## 架构

### 系统架构图

```mermaid
graph TB
    subgraph 前端
        UP[upload.html<br/>上传页面]
        LP[list.html<br/>列表页面]
    end

    subgraph Go 后端
        M[main.go<br/>路由注册]
        TH[tag_handler.go<br/>标签处理器]
        UH[upload_handler.go<br/>上传处理器]
        STH[subject_topic_handler.go<br/>题目处理器]
        TR[tag_repository.go<br/>标签仓储]
        SR[subject_topic_repository.go<br/>题目仓储]
    end

    subgraph PostgreSQL
        TT[topic.tag<br/>标签表]
        PT[topic.problem_tag<br/>关联表]
        ST[topic.subject_topic<br/>题目表]
    end

    UP -->|POST /api/confirm| UH
    UP -->|GET /api/tags| TH
    UP -->|POST /api/tags| TH
    LP -->|GET /api/problems?tag=X| STH
    LP -->|GET /api/tags| TH
    LP -->|PUT /api/problems/{id}/tags| TH
    LP -->|GET /api/tags/stats| TH

    M --> TH
    M --> UH
    M --> STH

    TH --> TR
    UH --> SR
    UH --> TR
    STH --> SR

    TR --> TT
    TR --> PT
    SR --> ST
    PT -.->|FK| ST
    PT -.->|FK| TT
```

### 请求处理序列图

#### 确认入库并关联标签

```mermaid
sequenceDiagram
    participant U as 用户浏览器
    participant UH as UploadHandler
    participant SR as SubjectTopicRepo
    participant TR as TagRepository
    participant DB as PostgreSQL

    U->>UH: POST /api/confirm {html, several, tag_ids}
    UH->>DB: BEGIN 事务
    UH->>SR: Insert(topic) [事务内]
    SR->>DB: INSERT INTO topic.subject_topic
    DB-->>SR: 返回 new_id
    SR-->>UH: topic.ID = new_id

    alt tag_ids 非空
        UH->>TR: SetProblemTags(new_id, tag_ids) [事务内]
        TR->>DB: DELETE FROM topic.problem_tag WHERE problem_id = new_id
        TR->>DB: INSERT INTO topic.problem_tag (problem_id, tag_id) VALUES ...
        alt 标签关联成功
            DB-->>TR: OK
            TR-->>UH: nil
            UH->>DB: COMMIT
            UH-->>U: {success: true, message: "题目已入库"}
        else 标签关联失败（如无效 tag_id）
            DB-->>TR: error
            TR-->>UH: error
            UH->>DB: COMMIT（题目保留）
            UH-->>U: {success: true, message: "题目已入库，但标签关联失败"}
        end
    else tag_ids 为空或未提供
        UH->>DB: COMMIT
        UH-->>U: {success: true, message: "题目已入库"}
    end
```

#### 知识点统计查询

```mermaid
sequenceDiagram
    participant U as 用户浏览器
    participant TH as TagHandler
    participant TR as TagRepository
    participant DB as PostgreSQL

    U->>TH: GET /api/tags/stats?s=3
    TH->>TR: GetTagStats(several=3)
    TR->>DB: SELECT t.id, t.name, COUNT(*), SUM(CASE right=0), SUM(CASE right=1)<br/>FROM tag JOIN problem_tag JOIN subject_topic<br/>WHERE several=3 GROUP BY t.id
    DB-->>TR: [{id, name, total, wrong, correct}, ...]
    TR-->>TH: []TagStats
    TH-->>U: {success: true, data: [{name, total, wrong, correct}, ...]}
```

## 组件与接口

### 新增文件

| 文件 | 职责 |
|------|------|
| `model/tag.go` | Tag 和 TagStats 数据模型定义 |
| `repository/tag_repository.go` | 标签与关联关系的数据库操作 |
| `handler/tag_handler.go` | 标签管理 API 处理器 |

### 修改文件

| 文件 | 修改内容 |
|------|----------|
| `main.go` | 注册标签相关路由 |
| `handler/upload_handler.go` | Confirm 方法支持 tag_ids 参数 |
| `handler/subject_topic_handler.go` | ProblemsJSON 支持 tag 筛选参数，返回题目附带 tags 字段 |
| `repository/subject_topic_repository.go` | FindAll 支持按 tag 筛选；Insert 返回新 ID；新增事务支持 |
| `model/subject_topic.go` | SubjectTopic 增加 Tags 字段；QueryParams 增加 TagID 字段 |
| `static/upload.html` | 确认入库区域增加标签选择组件 |
| `static/list.html` | 筛选栏增加标签选择器；题目项显示标签徽章；薄弱知识点统计区域 |

### 接口定义

#### TagRepository 接口

```go
// TagRepository 标签仓储接口
type TagRepository interface {
    // FindAllTags 获取所有标签，按名称排序
    FindAllTags() ([]model.Tag, error)

    // CreateTag 创建新标签，返回创建后的标签（含 ID 和 CreatedAt）
    // 若名称重复返回特定错误
    CreateTag(name string) (*model.Tag, error)

    // DeleteTag 删除指定 ID 的标签（级联删除关联记录）
    DeleteTag(id int) error

    // GetProblemTags 获取指定题目关联的所有标签
    GetProblemTags(problemID int) ([]model.Tag, error)

    // SetProblemTags 替换指定题目的所有标签关联
    // 使用事务内的 tx 执行；tag_ids 为空则清除所有关联
    SetProblemTags(tx *sql.Tx, problemID int, tagIDs []int) error

    // SetProblemTagsNonTx 非事务版本，用于列表页编辑标签
    SetProblemTagsNonTx(problemID int, tagIDs []int) error

    // ValidateTagIDs 验证给定的标签 ID 列表是否全部存在
    ValidateTagIDs(tagIDs []int) (bool, error)

    // GetTagStats 获取知识点统计数据
    // several 为 nil 时统计所有年级
    GetTagStats(several *int) ([]model.TagStats, error)

    // GetProblemTagsBatch 批量获取多个题目的标签（用于列表查询优化）
    GetProblemTagsBatch(problemIDs []int) (map[int][]model.Tag, error)
}
```

#### TagHandler 处理器

```go
// TagHandler 标签管理处理器
type TagHandler struct {
    tagRepo  repository.TagRepository
    topicRepo repository.SubjectTopicRepository
}

// HandleTags 路由分发：GET /api/tags（列表）和 POST /api/tags（创建）
func (h *TagHandler) HandleTags(w http.ResponseWriter, r *http.Request)

// HandleTagDelete 处理 DELETE /api/tags/{id}
func (h *TagHandler) HandleTagDelete(w http.ResponseWriter, r *http.Request)

// HandleProblemTags 路由分发：
//   GET /api/problems/{id}/tags（查询题目标签）
//   PUT /api/problems/{id}/tags（更新题目标签）
func (h *TagHandler) HandleProblemTags(w http.ResponseWriter, r *http.Request)

// HandleTagStats 处理 GET /api/tags/stats
func (h *TagHandler) HandleTagStats(w http.ResponseWriter, r *http.Request)
```

#### SubjectTopicRepository 接口扩展

```go
// 新增方法
// InsertWithTx 在事务中插入题目，返回新 ID
InsertWithTx(tx *sql.Tx, topic *model.SubjectTopic) (int, error)

// BeginTx 开启数据库事务
BeginTx() (*sql.Tx, error)
```

#### 修改后的 confirmRequest

```go
type confirmRequest struct {
    HTML    string `json:"html"`
    Several int    `json:"several"`
    TagIDs  []int  `json:"tag_ids"` // 新增：关联的标签 ID 列表
}
```

### 关键函数形式化规约

#### SetProblemTags

```
前置条件：
  - problemID > 0 且对应题目存在
  - tagIDs 中所有 ID 对应的标签存在（由调用方预先验证）
  - tx 为有效的数据库事务

后置条件：
  - problem_tag 表中 problem_id = problemID 的记录集合
    恰好等于 {(problemID, tid) | tid ∈ tagIDs}
  - 若 tagIDs 为空，则 problem_tag 中无 problem_id = problemID 的记录

不变量：
  - 其他 problem_id 的关联记录不受影响
  - tag 表和 subject_topic 表数据不变
```

#### GetTagStats

```
前置条件：
  - several 为 nil 或 several ∈ [1, 9]

后置条件：
  - 返回的 []TagStats 按 wrong 降序排列
  - 对每个 TagStats：total = wrong + correct
  - 对每个 TagStats：total >= 0, wrong >= 0, correct >= 0
  - 若 several != nil，则统计仅包含 subject_topic.several = *several 的题目

不变量：
  - 数据库状态不变（只读操作）
```

#### ValidateTagIDs

```
前置条件：
  - tagIDs 为非 nil 切片

后置条件：
  - 返回 (true, nil) 当且仅当 ∀ id ∈ tagIDs, ∃ tag ∈ topic.tag WHERE tag.id = id
  - 返回 (false, nil) 当且仅当 ∃ id ∈ tagIDs, ¬∃ tag ∈ topic.tag WHERE tag.id = id
  - tagIDs 为空切片时返回 (true, nil)
```

### 算法伪代码

#### Confirm 入库流程（含标签关联）

```
function Confirm(request):
    解析请求体 → {html, several, tag_ids}

    if html 为空:
        return 400, "题目内容不能为空"

    if several <= 0:
        several = 1

    tx = db.BeginTx()

    topic = new SubjectTopic{html, several, right=0}
    newID = topicRepo.InsertWithTx(tx, topic)
    if 插入失败:
        tx.Rollback()
        return 500, "保存题目失败"

    if tag_ids 非空:
        valid = tagRepo.ValidateTagIDs(tag_ids)
        if not valid:
            // 题目已插入，提交事务但警告标签关联失败
            tx.Commit()
            return 200, {success: true, message: "题目已入库，但标签关联失败"}

        err = tagRepo.SetProblemTags(tx, newID, tag_ids)
        if err:
            tx.Commit()  // 题目保留
            return 200, {success: true, message: "题目已入库，但标签关联失败"}

    tx.Commit()
    return 200, {success: true, message: "题目已入库"}
```

#### 题目列表查询（含标签信息）

```
function ProblemsJSON(request):
    解析查询参数 → {several, right, start_date, end_date, tag}

    if tag 参数存在:
        topics = topicRepo.FindAllWithTag(params)
    else:
        topics = topicRepo.FindAll(params)

    // 批量获取所有题目的标签
    problemIDs = [t.ID for t in topics]
    tagsMap = tagRepo.GetProblemTagsBatch(problemIDs)

    // 组装响应：每个题目附带 tags 字段
    for each topic in topics:
        topic.Tags = tagsMap[topic.ID] or []

    return 200, {success: true, data: topics}
```

#### 薄弱知识点统计

```
function GetTagStats(several):
    query = """
        SELECT t.id, t.name,
               COUNT(pt.problem_id) as total,
               COUNT(CASE WHEN st."right" = 0 THEN 1 END) as wrong,
               COUNT(CASE WHEN st."right" = 1 THEN 1 END) as correct
        FROM topic.tag t
        LEFT JOIN topic.problem_tag pt ON t.id = pt.tag_id
        LEFT JOIN topic.subject_topic st ON pt.problem_id = st.id
    """

    if several != nil:
        query += " WHERE st.several = $1"

    query += " GROUP BY t.id, t.name ORDER BY wrong DESC"

    执行查询并返回结果
```

## 数据模型

### 数据库表结构

#### topic.tag 表

```sql
CREATE TABLE topic.tag (
    id SERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_tag_name ON topic.tag(name);
```

#### topic.problem_tag 关联表

```sql
CREATE TABLE topic.problem_tag (
    problem_id INTEGER NOT NULL REFERENCES topic.subject_topic(id) ON DELETE CASCADE,
    tag_id INTEGER NOT NULL REFERENCES topic.tag(id) ON DELETE CASCADE,
    PRIMARY KEY (problem_id, tag_id)
);

CREATE INDEX idx_problem_tag_tag_id ON topic.problem_tag(tag_id);
CREATE INDEX idx_problem_tag_problem_id ON topic.problem_tag(problem_id);
```

### Go 数据模型

#### model/tag.go

```go
package model

import "time"

// Tag 知识点标签模型
type Tag struct {
    ID        int       `json:"id"`
    Name      string    `json:"name"`
    CreatedAt time.Time `json:"created_at"`
}

// TagStats 知识点统计数据
type TagStats struct {
    ID      int    `json:"id"`
    Name    string `json:"name"`
    Total   int    `json:"total"`   // 关联题目总数
    Wrong   int    `json:"wrong"`   // 未做对数量
    Correct int    `json:"correct"` // 已做对数量
}
```

#### SubjectTopic 扩展

```go
// SubjectTopic 题目模型（扩展）
type SubjectTopic struct {
    ID               int       `json:"id"`
    ExerciseProblems string    `json:"exercise_problems"`
    Answer           *string   `json:"answer"`
    Several          int       `json:"several"`
    Right            int       `json:"right"`
    CreatedAt        time.Time `json:"created_at"`
    UpdatedAt        time.Time `json:"updated_at"`
    Tags             []Tag     `json:"tags,omitempty"` // 新增：关联的标签列表
}

// QueryParams 查询参数（扩展）
type QueryParams struct {
    Several   *int
    Right     *int
    StartDate string
    EndDate   string
    TagID     *int // 新增：按标签 ID 筛选
}
```

### API 请求/响应格式

#### GET /api/tags 响应

```json
{
    "success": true,
    "message": "ok",
    "data": [
        {"id": 1, "name": "分数运算", "created_at": "2024-01-01T00:00:00Z"},
        {"id": 2, "name": "几何面积", "created_at": "2024-01-02T00:00:00Z"}
    ]
}
```

#### POST /api/tags 请求/响应

```json
// 请求
{"name": "方程求解"}

// 成功响应 (201)
{"success": true, "message": "创建成功", "data": {"id": 3, "name": "方程求解", "created_at": "..."}}

// 重复响应 (409)
{"success": false, "message": "标签已存在"}
```

#### PUT /api/problems/{id}/tags 请求

```json
{"tag_ids": [1, 3]}
```

#### GET /api/tags/stats 响应

```json
{
    "success": true,
    "message": "ok",
    "data": [
        {"id": 1, "name": "分数运算", "total": 15, "wrong": 10, "correct": 5},
        {"id": 2, "name": "几何面积", "total": 8, "wrong": 6, "correct": 2}
    ]
}
```

#### POST /api/confirm 请求（扩展）

```json
{
    "html": "<div>题目内容</div>",
    "several": 3,
    "tag_ids": [1, 2]
}
```


## 正确性属性

*属性（Property）是在系统所有有效执行中都应成立的特征或行为——本质上是对系统应做什么的形式化陈述。属性是人类可读规格说明与机器可验证正确性保证之间的桥梁。*

### Property 1: Tag JSON 序列化 round-trip

*For any* 有效的 Tag 对象（ID > 0，Name 非空，CreatedAt 为有效时间），将其 JSON 序列化后再反序列化，应得到与原始对象等价的 Tag。

**Validates: Requirements 1.5**

### Property 2: 空白标签名称被拒绝

*For any* 仅由空白字符（空格、制表符、换行符等）组成的字符串，作为标签名称提交创建请求时，系统应拒绝创建并返回错误。

**Validates: Requirements 2.3**

### Property 3: 重复标签名称被拒绝

*For any* 有效的标签名称字符串，连续创建两次同名标签，第一次应成功，第二次应返回"标签已存在"错误。

**Validates: Requirements 2.4**

### Property 4: 题目标签关联 round-trip

*For any* 有效的题目 ID 和任意有效标签 ID 集合（包括空集合），调用 SetProblemTags 设置关联后，调用 GetProblemTags 查询该题目的标签，返回的标签 ID 集合应与设置的集合完全一致。

**Validates: Requirements 3.1, 3.2, 3.3**

### Property 5: 无效标签 ID 验证

*For any* 包含至少一个数据库中不存在的标签 ID 的数组，ValidateTagIDs 应返回 false。

**Validates: Requirements 3.4**

### Property 6: 知识点统计不变量

*For any* 题目和标签关联数据集，GetTagStats 返回的统计结果应满足：(a) 每个 TagStats 的 total 等于 wrong + correct；(b) 结果列表按 wrong 降序排列，即对于相邻元素 stats[i].Wrong >= stats[i+1].Wrong。

**Validates: Requirements 8.1, 8.3**

## 错误处理

### API 层错误处理

| 场景 | HTTP 状态码 | 响应消息 |
|------|------------|----------|
| 标签名称为空或纯空白 | 400 | "标签名称不能为空" |
| 标签名称重复 | 409 | "标签已存在" |
| 标签 ID 不存在（删除） | 404 | "标签不存在" |
| tag_ids 包含无效 ID | 400 | "包含无效的标签 ID" |
| 题目 ID 无效 | 400 | "无效的题目 ID" |
| 题目不存在 | 404 | "题目不存在" |
| 数据库操作失败 | 500 | "服务器内部错误" |
| 请求体解析失败 | 400 | "请求参数格式错误" |
| 题目入库成功但标签关联失败 | 200 | "题目已入库，但标签关联失败" |

### 数据库层错误处理

- 唯一约束冲突（`tag.name`）：捕获 PostgreSQL 错误码 `23505`，转换为业务错误返回 409
- 外键约束冲突（`problem_tag.tag_id`）：捕获错误码 `23503`，转换为"包含无效的标签 ID"
- 事务失败：确保 Rollback 被调用，避免连接泄漏
- 所有 repository 方法返回 `error`，由 handler 层统一处理并转换为 HTTP 响应

### 前端错误处理

- API 请求失败时显示错误消息提示
- 标签创建重复时提示用户
- 标签编辑失败时恢复到修改前状态
- 网络错误时提示"网络错误，请检查连接后重试"

## 测试策略

### 属性测试（Property-Based Testing）

使用 Go 标准库 `testing/quick` 进行属性测试（与现有项目一致），每个属性测试至少运行 100 次迭代。

| 属性 | 测试文件 | 说明 |
|------|----------|------|
| Property 1: Tag JSON round-trip | `model/tag_test.go` | 生成随机 Tag，验证 JSON 序列化/反序列化 round-trip |
| Property 2: 空白名称拒绝 | `handler/tag_handler_test.go` | 生成随机空白字符串，验证创建被拒绝 |
| Property 3: 重复名称拒绝 | `handler/tag_handler_test.go` | 生成随机名称，验证重复创建返回 409 |
| Property 4: 标签关联 round-trip | `repository/tag_repository_test.go` | 生成随机标签 ID 集合，验证 Set/Get round-trip |
| Property 5: 无效 ID 验证 | `repository/tag_repository_test.go` | 生成包含无效 ID 的数组，验证返回 false |
| Property 6: 统计不变量 | `repository/tag_repository_test.go` | 验证统计结果满足 total=wrong+correct 且按 wrong 降序 |

每个属性测试需添加注释标签：
```
// Feature: knowledge-tags, Property {N}: {property_text}
```

### 单元测试

| 测试场景 | 测试文件 |
|----------|----------|
| TagHandler 各 API 端点正常流程 | `handler/tag_handler_test.go` |
| TagHandler 错误响应（400/404/409/500） | `handler/tag_handler_test.go` |
| Confirm 带 tag_ids 入库流程 | `handler/upload_handler_test.go` |
| Confirm 标签关联失败但题目保留 | `handler/upload_handler_test.go` |
| Content-Type 响应头验证 | `handler/tag_handler_test.go` |

### 集成测试

| 测试场景 | 说明 |
|----------|------|
| 级联删除：删除题目后关联记录清除 | 需要真实数据库 |
| 级联删除：删除标签后关联记录清除 | 需要真实数据库 |
| 按标签筛选题目列表 | 需要真实数据库 |
| 按年级筛选统计数据 | 需要真实数据库 |
| 事务行为：标签关联失败时题目保留 | 需要真实数据库 |
