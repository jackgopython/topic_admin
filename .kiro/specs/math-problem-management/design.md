# 设计文档：数学错题管理系统完善

## 概述

本项目是一个基于 Go + PostgreSQL 的数学错题管理系统，用于记录、管理和复习数学错题。系统当前已具备基础的数据模型和 Repository 层，但 HTTP 接口层和前端页面尚不完善。

本次设计旨在补全系统的 CRUD 完整链路，包括：实现真正的题目添加（表单提交）、答案查看（显示/隐藏）、题目编辑和删除接口、分页查询、错题统计，以及将已有的图片处理功能接入系统。整体遵循现有的四层架构（config / handler / model / repository），使用 net/http 标准库，前端采用服务端渲染 HTML + MathJax 的方式。

## 架构

系统采用经典的分层架构，浏览器通过 HTTP 请求访问 Handler 层，Handler 调用 Repository 层操作数据库。图片处理作为独立工具模块被 Handler 调用。

```mermaid
graph TD
    Browser[浏览器] -->|HTTP| Router[路由 main.go]
    Router --> PH[ProblemsHandler<br/>题目列表/分页/统计]
    Router --> AH[AnswerHandler<br/>答案查看]
    Router --> AddH[AddHandler<br/>题目添加]
    Router --> EditH[EditHandler<br/>题目编辑]
    Router --> DelH[DeleteHandler<br/>题目删除]
    Router --> RightH[RightHandler<br/>状态更新]
    
    PH --> Repo[SubjectTopicRepository]
    AH --> Repo
    AddH --> Repo
    EditH --> Repo
    DelH --> Repo
    RightH --> Repo
    
    Repo --> DB[(PostgreSQL<br/>topic.subject_topic)]
```

## 序列图

### 题目添加流程

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant H as SubjectTopicHandler
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    B->>H: GET /add (显示添加表单)
    H-->>B: 返回 HTML 表单页面

    B->>H: POST /add (提交表单数据)
    H->>H: 解析表单参数并校验
    H->>R: Insert(topic)
    R->>DB: INSERT INTO topic.subject_topic
    DB-->>R: 成功
    R-->>H: nil
    H-->>B: 302 重定向到 /problems
```

### 答案查看流程

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant H as SubjectTopicHandler
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    B->>H: GET /answer?id=42
    H->>R: FindByID(42)
    R->>DB: SELECT ... WHERE id = 42
    DB-->>R: 题目数据
    R-->>H: *SubjectTopic
    H-->>B: 返回包含答案的 HTML 页面
```

### 题目删除流程

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant H as SubjectTopicHandler
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    B->>H: POST /delete?id=42
    H->>H: 解析并校验 id 参数
    H->>R: Delete(42)
    R->>DB: DELETE FROM topic.subject_topic WHERE id = 42
    DB-->>R: 成功
    R-->>H: nil
    H-->>B: 302 重定向到 /problems
```


## 组件与接口

### 组件 1：SubjectTopicHandler（题目处理器）

**职责**：处理所有题目相关的 HTTP 请求，解析参数，调用 Repository，渲染 HTML 响应。

**新增/修改接口**：

```go
// Problems 题目列表（增强：支持分页）
// GET /problems?s=年级&r=状态&start_date=开始日期&end_date=结束日期&page=页码&size=每页数量
func (h *SubjectTopicHandler) Problems(w http.ResponseWriter, r *http.Request)

// Answer 查看指定题目的答案
// GET /answer?id=题目ID
func (h *SubjectTopicHandler) Answer(w http.ResponseWriter, r *http.Request)

// Add 添加题目
// GET /add → 返回添加表单页面
// POST /add → 处理表单提交，插入数据后重定向
func (h *SubjectTopicHandler) Add(w http.ResponseWriter, r *http.Request)

// Edit 编辑题目
// GET /edit?id=题目ID → 返回编辑表单页面（预填数据）
// POST /edit → 处理编辑提交，更新数据后重定向
func (h *SubjectTopicHandler) Edit(w http.ResponseWriter, r *http.Request)

// Delete 删除题目
// POST /delete?id=题目ID → 删除后重定向
func (h *SubjectTopicHandler) Delete(w http.ResponseWriter, r *http.Request)

// UpdateRight 更新题目正确状态
// POST /update-right?id=题目ID&right=状态值(0或1)
func (h *SubjectTopicHandler) UpdateRight(w http.ResponseWriter, r *http.Request)

// Stats 错题统计
// GET /stats → 返回统计页面
func (h *SubjectTopicHandler) Stats(w http.ResponseWriter, r *http.Request)
```

### 组件 2：SubjectTopicRepository（题目仓储）

**职责**：封装数据库操作，提供数据访问接口。

**新增接口**：

```go
// SubjectTopicRepository 题目仓储接口（扩展）
type SubjectTopicRepository interface {
    // 已有方法
    FindAll(params *model.QueryParams) ([]model.SubjectTopic, error)
    FindByID(id int) (*model.SubjectTopic, error)
    Insert(topic *model.SubjectTopic) error
    Delete(id int) error
    UpdateRight(id int, right int) error
    UpdateExerciseProblems(id int, exerciseProblems string) error

    // 新增方法
    Count(params *model.QueryParams) (int, error)           // 统计符合条件的题目总数（用于分页）
    Update(topic *model.SubjectTopic) error                 // 完整更新题目（题目内容、答案、年级、状态）
    GetStats() (*model.Stats, error)                        // 获取错题统计数据
}
```

## 数据模型

### SubjectTopic（题目模型 - 现有，无需修改）

```go
type SubjectTopic struct {
    ID               int       `json:"id"`                // 主键
    ExerciseProblems string    `json:"exercise_problems"` // 题目内容（支持 HTML/MathJax）
    Answer           *string   `json:"answer"`            // 答案（可为空）
    Several          int       `json:"several"`           // 年级
    Right            int       `json:"right"`             // 正确状态：0=未掌握，1=已掌握
    CreatedAt        time.Time `json:"created_at"`        // 创建时间
    UpdatedAt        time.Time `json:"updated_at"`        // 更新时间
}
```

### QueryParams（查询参数 - 扩展）

```go
type QueryParams struct {
    Several   *int   // 年级筛选
    Right     *int   // 正确状态筛选
    StartDate string // 开始日期
    EndDate   string // 结束日期
    Page      int    // 页码（从1开始，默认1）
    PageSize  int    // 每页数量（默认20）
}
```

**校验规则**：
- Page 必须 >= 1，默认值为 1
- PageSize 必须在 1~100 之间，默认值为 20
- Several 有效值为 0~12（对应学前到高三）
- Right 有效值为 0 或 1

### Stats（统计模型 - 新增）

```go
// Stats 错题统计数据
type Stats struct {
    Total       int            // 题目总数
    Mastered    int            // 已掌握数量（right=1）
    NotMastered int            // 未掌握数量（right=0）
    BySeveral   map[int]int    // 按年级分组的题目数量
}
```

### PageResult（分页结果 - 新增）

```go
// PageResult 分页查询结果
type PageResult struct {
    Items      []SubjectTopic // 当前页数据
    Total      int            // 总记录数
    Page       int            // 当前页码
    PageSize   int            // 每页数量
    TotalPages int            // 总页数
}
```


## 关键函数与形式化规约

### 函数 1：Problems（题目列表 - 增强分页）

```go
func (h *SubjectTopicHandler) Problems(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- `r.Method` 为 GET
- 查询参数 `page` 和 `size` 为合法正整数或为空（使用默认值）

**后置条件**：
- 返回 HTTP 200，Content-Type 为 `text/html; charset=utf-8`
- HTML 包含当前页的题目列表、分页导航、筛选表单
- 若查询出错，返回 HTTP 500

**循环不变量**：
- 渲染题目列表时，已处理的题目索引 = 全局序号（(page-1)*pageSize + i + 1）

### 函数 2：Answer（答案查看）

```go
func (h *SubjectTopicHandler) Answer(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- `r.Method` 为 GET
- 查询参数 `id` 为合法正整数

**后置条件**：
- 若题目存在且有答案：返回 HTTP 200，HTML 包含题目内容和答案
- 若题目存在但无答案：返回 HTTP 200，HTML 显示"暂无答案"
- 若题目不存在：返回 HTTP 404
- 若 id 参数缺失或非法：返回 HTTP 400

### 函数 3：Add（题目添加）

```go
func (h *SubjectTopicHandler) Add(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- GET 请求：无额外条件
- POST 请求：表单包含 `exercise_problems`（非空）、`answer`（可选）、`several`（合法整数）

**后置条件**：
- GET：返回 HTTP 200，HTML 添加表单页面
- POST 成功：数据库新增一条记录，HTTP 302 重定向到 `/problems`
- POST 校验失败：返回 HTTP 400，显示错误信息
- POST 数据库错误：返回 HTTP 500

### 函数 4：Edit（题目编辑）

```go
func (h *SubjectTopicHandler) Edit(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- GET 请求：查询参数 `id` 为合法正整数
- POST 请求：表单包含 `id`（合法正整数）、`exercise_problems`（非空）、`answer`（可选）、`several`（合法整数）、`right`（0 或 1）

**后置条件**：
- GET 成功：返回 HTTP 200，HTML 编辑表单（预填现有数据）
- GET 题目不存在：返回 HTTP 404
- POST 成功：数据库更新对应记录，HTTP 302 重定向到 `/problems`
- POST 校验失败：返回 HTTP 400

### 函数 5：Delete（题目删除）

```go
func (h *SubjectTopicHandler) Delete(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- `r.Method` 为 POST
- 查询参数 `id` 为合法正整数

**后置条件**：
- 成功：数据库删除对应记录，HTTP 302 重定向到 `/problems`
- id 缺失或非法：返回 HTTP 400
- 数据库错误：返回 HTTP 500

### 函数 6：Stats（错题统计）

```go
func (h *SubjectTopicHandler) Stats(w http.ResponseWriter, r *http.Request)
```

**前置条件**：
- `r.Method` 为 GET

**后置条件**：
- 返回 HTTP 200，HTML 包含统计数据：总题数、已掌握数、未掌握数、按年级分布
- 数据库错误：返回 HTTP 500

### 函数 7：Count（分页计数）

```go
func (r *subjectTopicRepository) Count(params *model.QueryParams) (int, error)
```

**前置条件**：
- `params` 非 nil

**后置条件**：
- 返回符合筛选条件的题目总数
- 返回值 >= 0
- 筛选条件与 FindAll 使用相同的 WHERE 子句逻辑

### 函数 8：Update（完整更新题目）

```go
func (r *subjectTopicRepository) Update(topic *model.SubjectTopic) error
```

**前置条件**：
- `topic` 非 nil
- `topic.ID` > 0

**后置条件**：
- 数据库中 id 对应的记录被更新（exercise_problems, answer, several, right）
- `updated_at` 字段自动更新为当前时间
- 若 id 不存在，不报错（affected rows = 0）

### 函数 9：GetStats（获取统计数据）

```go
func (r *subjectTopicRepository) GetStats() (*model.Stats, error)
```

**前置条件**：
- 数据库连接可用

**后置条件**：
- 返回 Stats 结构体，包含 Total、Mastered、NotMastered、BySeveral
- Total = Mastered + NotMastered
- BySeveral 中所有值之和 = Total


## 算法伪代码

### 分页查询算法

```go
// 分页查询题目列表
// 输入: params *QueryParams（包含筛选条件和分页参数）
// 输出: *PageResult（分页结果）, error
func (h *SubjectTopicHandler) paginatedQuery(params *model.QueryParams) (*model.PageResult, error) {
    // 1. 规范化分页参数
    if params.Page < 1 {
        params.Page = 1
    }
    if params.PageSize < 1 || params.PageSize > 100 {
        params.PageSize = 20
    }

    // 2. 查询总数
    total, err := h.repo.Count(params)
    if err != nil {
        return nil, err
    }

    // 3. 计算总页数
    totalPages := (total + params.PageSize - 1) / params.PageSize
    // 不变量: totalPages >= 0 且 totalPages * pageSize >= total

    // 4. 查询当前页数据
    items, err := h.repo.FindAll(params)
    if err != nil {
        return nil, err
    }

    // 5. 构建分页结果
    // 后置条件: len(items) <= params.PageSize
    return &model.PageResult{
        Items:      items,
        Total:      total,
        Page:       params.Page,
        PageSize:   params.PageSize,
        TotalPages: totalPages,
    }, nil
}
```

### 表单提交处理算法

```go
// 处理题目添加/编辑的表单提交
// 输入: r *http.Request（POST 请求）
// 输出: *SubjectTopic（解析后的题目）, error
func parseTopicForm(r *http.Request) (*model.SubjectTopic, error) {
    // 1. 解析表单
    if err := r.ParseForm(); err != nil {
        return nil, fmt.Errorf("表单解析失败")
    }

    // 2. 提取并校验必填字段
    exerciseProblems := strings.TrimSpace(r.FormValue("exercise_problems"))
    if exerciseProblems == "" {
        return nil, fmt.Errorf("题目内容不能为空")
    }

    // 3. 解析年级
    several, err := strconv.Atoi(r.FormValue("several"))
    if err != nil || several < 0 || several > 12 {
        return nil, fmt.Errorf("年级参数无效")
    }

    // 4. 解析答案（可选）
    var answer *string
    if ans := strings.TrimSpace(r.FormValue("answer")); ans != "" {
        answer = &ans
    }

    // 5. 解析正确状态（编辑时使用，默认0）
    right := 0
    if r := r.FormValue("right"); r == "1" {
        right = 1
    }

    // 后置条件: 返回的 topic 中 ExerciseProblems 非空
    return &model.SubjectTopic{
        ExerciseProblems: exerciseProblems,
        Answer:           answer,
        Several:          several,
        Right:            right,
    }, nil
}
```

### 统计数据查询算法

```go
// 获取错题统计数据
// 输入: 无
// 输出: *Stats, error
func (r *subjectTopicRepository) GetStats() (*model.Stats, error) {
    stats := &model.Stats{
        BySeveral: make(map[int]int),
    }

    // 1. 查询总数和掌握情况
    // SQL: SELECT COUNT(*) as total,
    //             SUM(CASE WHEN "right" = 1 THEN 1 ELSE 0 END) as mastered
    //      FROM topic.subject_topic
    // 不变量: total = mastered + notMastered

    // 2. 按年级分组统计
    // SQL: SELECT several, COUNT(*) as count
    //      FROM topic.subject_topic
    //      GROUP BY several ORDER BY several
    // 不变量: sum(bySeveral[*]) = total

    return stats, nil
}
```

## 示例用法

### 路由注册（main.go 改造）

```go
func main() {
    cfg := config.LoadConfig()
    db, err := config.InitDB(cfg)
    if err != nil {
        log.Fatal("数据库初始化失败:", err)
    }
    defer db.Close()

    topicRepo := repository.NewSubjectTopicRepository(db)
    topicHandler := handler.NewSubjectTopicHandler(topicRepo)

    // 题目列表（支持分页和筛选）
    http.HandleFunc("/problems", topicHandler.Problems)
    // 查看答案
    http.HandleFunc("/answer", topicHandler.Answer)
    // 添加题目（GET=表单, POST=提交）
    http.HandleFunc("/add", topicHandler.Add)
    // 编辑题目（GET=表单, POST=提交）
    http.HandleFunc("/edit", topicHandler.Edit)
    // 删除题目（POST）
    http.HandleFunc("/delete", topicHandler.Delete)
    // 更新正确状态（POST）
    http.HandleFunc("/update-right", topicHandler.UpdateRight)
    // 错题统计
    http.HandleFunc("/stats", topicHandler.Stats)

    log.Printf("服务器启动，监听端口 :%s", cfg.ServerPort)
    log.Fatal(http.ListenAndServe(":"+cfg.ServerPort, nil))
}
```

### 前端页面交互示例

```go
// 题目列表页面中的操作按钮示例
fmt.Sprintf(`
<div class="topic-item">
    <div class="topic-content">%d、%s</div>
    <div class="topic-actions">
        <a href="/answer?id=%d">查看答案</a>
        <a href="/edit?id=%d">编辑</a>
        <form method="POST" action="/delete?id=%d"
              onsubmit="return confirm('确定要删除这道题吗？')">
            <button type="submit">删除</button>
        </form>
        <form method="POST" action="/update-right?id=%d&right=%d">
            <button type="submit">%s</button>
        </form>
    </div>
</div>
`, index, topic.ExerciseProblems, topic.ID, topic.ID, topic.ID,
   topic.ID, toggleRight, rightLabel)
```

