# 设计文档：数学题图片转 HTML 入库（math-image-to-html）

## 概述

本功能为数学错题管理系统新增"图片上传 → OCR 识别 → HTML 存储"的完整链路。用户通过 HTTP 接口上传数学题图片，系统调用外部 OCR/AI 服务将图片中的数学题内容（含公式）识别并转换为包含 MathJax 兼容 LaTeX 标记的 HTML 片段，最终将 HTML 内容作为 `exercise_problems` 字段写入 PostgreSQL 数据库。

该功能复用现有的 `SubjectTopic` 模型和 `SubjectTopicRepository`，新增一个 OCR 服务层负责图片识别与 HTML 转换，并在 Handler 层新增上传接口。前端已使用 MathJax 渲染，因此只需确保后端输出的 HTML 中数学公式以 `\(...\)` 或 `$$...$$` 格式包裹即可。

系统采用分层架构：Handler 接收请求 → OCR Service 识别转换 → Repository 持久化，各层通过接口解耦，便于后续替换 OCR 提供商或扩展功能。

## 架构

### 整体架构图

```mermaid
graph TD
    Client[客户端/浏览器] -->|POST /upload 上传图片| Handler[UploadHandler]
    Handler -->|解析 multipart 表单| Validator[图片校验]
    Validator -->|校验通过| OCRService[OCR 服务层]
    OCRService -->|调用外部 API| ExternalAPI[外部 OCR/AI 服务]
    ExternalAPI -->|返回识别结果| OCRService
    OCRService -->|返回 HTML 内容| Handler
    Handler -->|构建 SubjectTopic| Repository[SubjectTopicRepository]
    Repository -->|INSERT| DB[(PostgreSQL)]
    Handler -->|返回 JSON 响应| Client
```

### 数据流向图

```mermaid
graph LR
    A[图片文件 jpg/png] --> B[Base64 编码]
    B --> C[OCR API 请求]
    C --> D[识别文本 + LaTeX 公式]
    D --> E[HTML 片段组装]
    E --> F[exercise_problems 字段]
    F --> G[PostgreSQL 存储]
```

## 时序图

### 主流程：图片上传并转换入库

```mermaid
sequenceDiagram
    participant C as 客户端
    participant H as UploadHandler
    participant V as 图片校验
    participant O as OCRService
    participant API as 外部 OCR API
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    C->>H: POST /upload (multipart/form-data)
    H->>V: 校验图片格式和大小
    
    alt 校验失败
        V-->>H: 返回错误
        H-->>C: 400 Bad Request
    end
    
    V-->>H: 校验通过
    H->>O: RecognizeImage(imageBytes)
    O->>O: Base64 编码图片
    O->>API: 发送识别请求
    API-->>O: 返回识别结果（文本 + LaTeX）
    O->>O: 组装 HTML 片段
    O-->>H: 返回 HTML 字符串
    
    H->>H: 构建 SubjectTopic 对象
    H->>R: Insert(topic)
    R->>DB: INSERT INTO topic.subject_topic
    DB-->>R: 成功
    R-->>H: nil
    H-->>C: 200 JSON {id, message}
```

### 异常流程：OCR 服务不可用

```mermaid
sequenceDiagram
    participant C as 客户端
    participant H as UploadHandler
    participant O as OCRService
    participant API as 外部 OCR API

    C->>H: POST /upload (multipart/form-data)
    H->>O: RecognizeImage(imageBytes)
    O->>API: 发送识别请求
    API-->>O: 超时/错误
    O-->>H: 返回 error
    H-->>C: 502 Bad Gateway {error: "OCR 服务暂不可用"}
```

## 组件与接口

### 组件 1：OCRService（OCR 服务层）

**职责**：封装外部 OCR/AI 服务的调用逻辑，将图片字节流转换为 HTML 内容。

```go
// OCRService OCR 识别服务接口
type OCRService interface {
    // RecognizeImage 将图片字节流识别为包含数学公式的 HTML
    // imageBytes: 图片原始字节
    // 返回: HTML 字符串（含 MathJax 兼容的 LaTeX 标记）和错误
    RecognizeImage(imageBytes []byte) (string, error)
}
```

**设计决策**：
- 使用接口定义，便于替换不同的 OCR 提供商（如百度 OCR、Mathpix、GPT-4 Vision 等）
- HTML 输出中数学公式使用 `\(...\)` 行内格式或 `$$...$$` 块级格式，与前端 MathJax 配置兼容
- 内部处理 Base64 编码，调用方只需传入原始字节

### 组件 2：UploadHandler（上传处理器）

**职责**：处理图片上传 HTTP 请求，协调校验、OCR 识别和数据库存储。

```go
// UploadHandler 图片上传处理器
type UploadHandler struct {
    ocrService OCRService
    repo       repository.SubjectTopicRepository
}

// Upload 处理图片上传请求
// 接受 multipart/form-data，字段名 "image" 为图片文件
// 可选表单字段: "several"（年级，默认1）, "answer"（答案）
func (h *UploadHandler) Upload(w http.ResponseWriter, r *http.Request)
```

**职责清单**：
- 解析 multipart 表单数据
- 校验图片格式（仅允许 jpg/png）和大小（上限 10MB）
- 调用 OCRService 进行识别
- 构建 SubjectTopic 并调用 Repository 入库
- 返回 JSON 格式响应

### 组件 3：SubjectTopicRepository（已有，复用）

**职责**：数据持久化层，复用现有的 `Insert` 方法将识别结果写入数据库。

## 数据模型

### 现有模型：SubjectTopic（无需修改）

```go
// SubjectTopic 题目模型（已有，无需修改）
type SubjectTopic struct {
    ID               int       `json:"id"`
    ExerciseProblems string    `json:"exercise_problems"` // 存储 HTML 内容
    Answer           *string   `json:"answer"`
    Several          int       `json:"several"`           // 年级
    Right            int       `json:"right"`             // 正确状态
    CreatedAt        time.Time `json:"created_at"`
    UpdatedAt        time.Time `json:"updated_at"`
}
```

### 新增模型：UploadResponse

```go
// UploadResponse 上传接口的 JSON 响应
type UploadResponse struct {
    Success bool   `json:"success"`
    Message string `json:"message"`
    HTML    string `json:"html,omitempty"` // 预览用，返回识别后的 HTML
}
```

### 新增模型：OCRConfig

```go
// OCRConfig OCR 服务配置
type OCRConfig struct {
    APIEndpoint string // OCR API 地址
    APIKey      string // API 密钥
    Timeout     int    // 请求超时时间（秒）
}
```

**校验规则**：
- 图片格式：仅支持 `image/jpeg`、`image/png`
- 图片大小：不超过 10MB
- OCR 返回的 HTML 不能为空字符串
- `several` 字段必须为正整数

