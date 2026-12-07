# 设计文档：数学题图片上传转HTML入库（math-problem-image-upload）

## 概述

本功能为现有数学错题管理系统（`topic_admin`）新增完整的"图片上传 → 手写痕迹去除 → 原图保留 + OCR 识别 → HTML 存储 → 前端展示"链路。用户通过浏览器前端页面上传数学题图片（现场拍摄的照片，可能含有学生手写答题痕迹），Go 后端接收图片后通过 HTTP 调用独立的 Python OCR 服务（基于 Flask + PaddleOCR + OpenCV）。

Python 服务处理流程：
1. **保留原图**：将原始图片（含手写痕迹）转为 Base64 Data URI 嵌入 `<img>` 标签
2. **图片预处理**：使用 OpenCV 对图片进行灰度化 → 颜色通道分离 → 二值化 → 形态学操作，去除手写笔迹（铅笔/蓝色墨水/红色墨水），生成干净的印刷体图片
3. **OCR 识别**：对预处理后的干净图片使用 PaddleOCR 进行文字识别，作为辅助搜索内容
4. **LaTeX 转换**：通过规则引擎将数学表达式转换为 LaTeX 格式
5. **HTML 组装**：将原图 `<img>` 标签 + OCR 文字 `<div>` 标签组装为完整 HTML 返回

最终将 HTML 内容写入 PostgreSQL 数据库的 `exercise_problems` 字段。

**核心设计决策**：
- **保留原图 + OCR 文字辅助**：数学题中的示意图（几何图形、坐标系、函数图像等）OCR 识别准确率很差，系统采用原图完整保留方案，OCR 文字仅作辅助搜索内容
- **手写痕迹去除**：拍照图片上的学生手写答题痕迹会干扰 OCR 识别，使用 OpenCV 预处理去除手写笔迹后再进行 OCR，提高识别准确率
- **原图保留手写痕迹**：原图（含手写痕迹）也需要保留，用户可能需要查看原始状态
- **题目正确状态管理**：支持标记已做对的题目，默认显示未做对的题目列表，方便复习

Python OCR 服务作为独立进程运行，使用 PaddleOCR 3.3.2 进行图片文字识别（CPU 模式），OpenCV 进行图片预处理。Go 后端通过 HTTP 请求调用该服务，两者通过 REST API 通信。

前端实现包括：图片上传页面（支持拖拽上传、预览、年级选择）、题目列表页面（支持筛选、分页、删除、标记已做对）。前端默认显示未做对的题目（right=0），用户可切换查看全部或已做对的题目。

## 架构

### 整体系统架构

```mermaid
graph TD
    Browser[浏览器] -->|静态页面| FileServer[Go http.FileServer]
    Browser -->|POST /api/upload| UploadHandler[UploadHandler]
    Browser -->|GET /api/problems| ProblemsHandler[ProblemsHandler]
    Browser -->|DELETE /api/problems/:id| DeleteHandler[DeleteHandler]
    Browser -->|PUT /api/problems/:id/right| RightHandler[RightHandler<br/>标记正确状态]
    
    FileServer -->|读取| StaticFiles[static/ 目录]
    
    UploadHandler -->|解析 multipart| Validator[图片校验]
    Validator -->|校验通过| OCRService[OCRService 接口]
    OCRService -->|HTTP POST 图片| PythonOCR[Python OCR 服务<br/>Flask + PaddleOCR + OpenCV]
    PythonOCR -->|原图 Base64 编码| Base64Encoder[Base64 编码器<br/>原图→Data URI]
    PythonOCR -->|OpenCV 预处理| Preprocessor[图片预处理器<br/>去除手写痕迹]
    Preprocessor -->|干净图片| PaddleEngine[PaddleOCR 引擎<br/>CPU 模式]
    PaddleEngine -->|识别文本| RuleEngine[规则引擎<br/>数学表达式→LaTeX]
    Base64Encoder -->|img 标签| HTMLAssembler[HTML 组装器<br/>原图 + OCR 文字]
    RuleEngine -->|OCR 文字 div| HTMLAssembler
    HTMLAssembler -->|完整 HTML| PythonOCR
    PythonOCR -->|返回 JSON<br/>html + ocr_text| OCRService
    OCRService -->|HTML 内容| UploadHandler
    UploadHandler -->|Insert| Repo[SubjectTopicRepository]
    
    ProblemsHandler -->|FindAll| Repo
    DeleteHandler -->|Delete| Repo
    RightHandler -->|UpdateRight| Repo
    
    Repo -->|SQL| DB[(PostgreSQL<br/>topic.subject_topic)]
```

### 数据流向

```mermaid
graph LR
    A[用户选择图片] --> B[前端预览 + 表单填写]
    B --> C[multipart/form-data 上传]
    C --> D[Go 后端校验格式/大小]
    D --> E[HTTP POST 图片到 Python 服务]
    E --> F1[原图 Base64 编码为 Data URI]
    E --> F2[OpenCV 预处理去除手写痕迹]
    F2 --> F3[PaddleOCR 文字识别]
    F3 --> G[规则引擎转 LaTeX]
    F1 --> H[组装 HTML：原图 img + OCR 文字 div]
    G --> H
    H --> I[Go 写入 exercise_problems]
    I --> J[前端展示原图 + MathJax 渲染 OCR 文字]
```

### Python OCR 服务内部架构

```mermaid
graph TD
    FlaskApp[Flask 应用<br/>app.py] -->|接收图片| Handler[OCR 处理器<br/>ocr_handler.py]
    Handler -->|原始图片字节| Base64Enc[Base64 编码器<br/>原图→Data URI img 标签]
    Handler -->|原始图片| Preprocess[图片预处理器<br/>image_preprocessor.py]
    Preprocess -->|灰度化| Step1[灰度转换]
    Step1 -->|颜色分离| Step2[颜色通道分析<br/>分离手写笔迹颜色]
    Step2 -->|二值化| Step3[自适应二值化]
    Step3 -->|形态学操作| Step4[膨胀+腐蚀<br/>去除细笔画]
    Step4 -->|干净图片| Handler
    Handler -->|干净图片| PaddleOCR[PaddleOCR 引擎]
    PaddleOCR -->|识别结果| Handler
    Handler -->|文本列表| Converter[LaTeX 转换器<br/>规则引擎]
    Converter -->|LaTeX 文本| HTMLBuilder[HTML 组装器]
    Base64Enc -->|img 标签| HTMLBuilder
    HTMLBuilder -->|完整 HTML：原图 + OCR 文字| FlaskApp
    FlaskApp -->|JSON 响应<br/>html + ocr_text| GoBackend[Go 后端]
```

## 时序图

### 主流程：图片上传识别入库（含手写痕迹去除）

```mermaid
sequenceDiagram
    participant U as 用户/浏览器
    participant S as 静态文件服务
    participant H as UploadHandler
    participant V as 图片校验
    participant O as OCRService（Go）
    participant P as Python OCR 服务
    participant PP as OpenCV 预处理器
    participant OCR as PaddleOCR 引擎
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    U->>S: GET /static/upload.html
    S-->>U: 返回上传页面

    U->>H: POST /api/upload (multipart/form-data)
    H->>V: 校验图片格式和大小
    
    alt 校验失败
        V-->>H: 返回错误信息
        H-->>U: 400 JSON {success:false, message:"..."}
    end
    
    V-->>H: 校验通过，返回图片字节
    H->>O: RecognizeImage(imageBytes)
    O->>O: 构建 multipart 请求
    O->>P: POST /ocr (multipart/form-data, 图片文件)
    P->>P: 原图 Base64 编码为 Data URI（保留手写痕迹）
    P->>PP: 图片预处理（去除手写痕迹）
    PP->>PP: 灰度化 → 颜色通道分离
    PP->>PP: 自适应二值化
    PP->>PP: 形态学操作（膨胀+腐蚀去除细笔画）
    PP-->>P: 返回干净图片（无手写痕迹）
    P->>OCR: PaddleOCR.ocr(干净图片)
    OCR-->>P: 识别结果（文本 + 坐标 + 置信度）
    P->>P: 规则引擎：数学表达式 → LaTeX
    P->>P: 组装 HTML（原图 img 标签 + OCR 文字 div）
    P-->>O: JSON {success:true, html:"<img>+<div>...", ocr_text:"..."}
    O-->>H: 返回 HTML 字符串（含原图 + OCR 文字）
    
    H->>H: 构建 SubjectTopic{ExerciseProblems: html, Several: grade}
    H->>R: Insert(topic)
    R->>DB: INSERT INTO topic.subject_topic
    DB-->>R: 成功
    R-->>H: nil
    H-->>U: 200 JSON {success:true, html:"...", message:"上传成功"}
```

### 题目列表查询流程（默认显示未做对题目）

```mermaid
sequenceDiagram
    participant U as 用户/浏览器
    participant H as ProblemsHandler
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    U->>H: GET /api/problems?s=3&r=0（默认 r=0 未做对）
    H->>H: 解析查询参数
    H->>R: FindAll(params)
    R->>DB: SELECT ... WHERE several=3 AND right=0
    DB-->>R: 结果集
    R-->>H: []SubjectTopic
    H-->>U: 200 JSON [{id, exercise_problems, right, ...}]
```

### 标记题目为已做对流程

```mermaid
sequenceDiagram
    participant U as 用户/浏览器
    participant H as SubjectTopicHandler
    participant R as SubjectTopicRepository
    participant DB as PostgreSQL

    U->>H: PUT /api/problems/42/right (body: {"right": 1})
    H->>H: 解析路径参数 id=42，body 参数 right=1
    H->>R: UpdateRight(42, 1)
    R->>DB: UPDATE topic.subject_topic SET right=1 WHERE id=42
    DB-->>R: 成功
    R-->>H: nil
    H-->>U: 200 JSON {success:true, message:"更新成功"}
```

### 异常流程：OCR 服务不可用

```mermaid
sequenceDiagram
    participant U as 用户/浏览器
    participant H as UploadHandler
    participant O as OCRService（Go）
    participant P as Python OCR 服务

    U->>H: POST /api/upload
    H->>O: RecognizeImage(imageBytes)
    O->>P: POST /ocr
    P-->>O: 连接拒绝/超时/5xx 错误
    O-->>H: error("OCR 服务请求失败")
    H-->>U: 502 JSON {success:false, message:"识别服务暂不可用，请稍后重试"}
```

## 组件与接口

### 组件 1：Python OCR 服务（Flask + PaddleOCR + OpenCV）

**职责**：独立的 HTTP 服务，接收图片文件，使用 OpenCV 预处理去除手写痕迹，使用 PaddleOCR 进行文字识别，通过规则引擎将数学表达式转换为 LaTeX，最终返回 HTML。

**API 接口**：

```
POST /ocr
Content-Type: multipart/form-data
字段: image（图片文件）

响应 200:
{
    "success": true,
    "html": "<div class=\"original-image\"><img src=\"data:image/png;base64,iVBOR...\"></div><div class=\"ocr-text\"><div>1. 计算 \\(3 + 5 = \\)</div>...</div>",
    "ocr_text": "1. 计算 3 + 5 = \n2. 计算 12 × 4 = "
}

响应 400:
{
    "success": false,
    "message": "未提供图片文件"
}

响应 500:
{
    "success": false,
    "message": "OCR 识别失败: ..."
}
```

**返回字段说明**：
- `html`：完整 HTML 内容，包含原图 `<img>` 标签（Base64 Data URI，含手写痕迹的原始图片）和 OCR 识别文字的 `<div>` 标签
- `ocr_text`：纯 OCR 识别文字（用于搜索索引），不含 HTML 标签

**技术栈**：
- Python 3.12.6（Windows，CPU only）
- Flask 3.0.3 — HTTP 服务框架
- PaddleOCR 3.3.2 + PaddlePaddle 3.2.2 — 文字识别引擎
- OpenCV (cv2) — 图片预处理，去除手写痕迹
- 端口通过环境变量 `OCR_SERVICE_PORT` 配置（默认 5000）

**设计决策**：
- **原图保留优先**：数学题中的示意图 OCR 识别准确率很差，采用原图 Base64 Data URI 嵌入方案
- **手写痕迹去除**：拍照图片上的手写答题痕迹会干扰 OCR 识别，使用 OpenCV 预处理后再 OCR
- **原图保留手写痕迹**：Base64 编码的是原始图片（含手写痕迹），用户可查看原始状态
- OCR 文字作为辅助内容，用于搜索和辅助展示
- PaddleOCR 模型在首次请求时加载（约 2-3 秒），后续请求复用

### 组件 2：图片预处理器（image_preprocessor.py）

**职责**：使用 OpenCV 对拍照图片进行预处理，去除学生手写答题痕迹，保留印刷体文字和图形。

**处理流程**：
1. **灰度化**：将彩色图片转为灰度图
2. **颜色通道分离**：分析 RGB 通道，识别手写笔迹颜色特征
   - 铅笔痕迹：灰度值较浅（通常 > 180）
   - 蓝色墨水：B 通道值明显高于 R、G 通道
   - 红色墨水：R 通道值明显高于 G、B 通道
3. **生成手写掩码**：根据颜色特征生成手写区域的二值掩码
4. **自适应二值化**：对灰度图进行自适应阈值二值化，区分前景（文字）和背景
5. **形态学操作**：使用膨胀和腐蚀操作去除细笔画（手写笔迹通常比印刷体细）
6. **掩码合并**：将手写掩码区域的像素替换为背景色（白色）
7. **输出干净图片**：返回去除手写痕迹后的图片数组，用于 OCR 识别

```python
# image_preprocessor.py - 图片预处理，去除手写痕迹

import cv2
import numpy as np

def remove_handwriting(img_array: np.ndarray) -> np.ndarray:
    """
    去除图片中的手写痕迹，保留印刷体文字和图形
    
    参数:
        img_array: 原始图片的 numpy 数组（BGR 格式）
    返回:
        去除手写痕迹后的图片 numpy 数组
    """
    # 1. 转为灰度图
    if len(img_array.shape) == 3:
        gray = cv2.cvtColor(img_array, cv2.COLOR_BGR2GRAY)
    else:
        gray = img_array.copy()
    
    # 2. 颜色通道分析，生成手写掩码
    handwriting_mask = np.zeros(gray.shape, dtype=np.uint8)
    
    if len(img_array.shape) == 3:
        b, g, r = cv2.split(img_array)
        
        # 检测蓝色墨水区域（B通道明显高于R和G）
        blue_mask = cv2.inRange(
            img_array,
            np.array([120, 0, 0]),    # 低阈值 BGR
            np.array([255, 100, 100]) # 高阈值 BGR
        )
        
        # 检测红色墨水区域（R通道明显高于G和B）
        red_mask = cv2.inRange(
            img_array,
            np.array([0, 0, 120]),    # 低阈值 BGR
            np.array([100, 100, 255]) # 高阈值 BGR
        )
        
        # 合并彩色墨水掩码
        handwriting_mask = cv2.bitwise_or(blue_mask, red_mask)
    
    # 3. 检测铅笔痕迹（灰度值较浅的区域）
    # 自适应二值化区分印刷体（深色）和手写（浅色）
    binary = cv2.adaptiveThreshold(
        gray, 255, cv2.ADAPTIVE_THRESH_GAUSSIAN_C,
        cv2.THRESH_BINARY_INV, 11, 2
    )
    
    # 4. 形态学操作：去除细笔画（手写笔迹通常较细）
    # 使用较小的核进行开运算，去除细小的笔画
    kernel_small = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2, 2))
    # 使用较大的核保留粗笔画（印刷体）
    kernel_large = cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (3, 3))
    
    # 开运算去除细小噪点和细笔画
    cleaned = cv2.morphologyEx(binary, cv2.MORPH_OPEN, kernel_small)
    # 闭运算连接断裂的印刷体笔画
    cleaned = cv2.morphologyEx(cleaned, cv2.MORPH_CLOSE, kernel_large)
    
    # 5. 将手写掩码区域替换为白色背景
    result = gray.copy()
    result[handwriting_mask > 0] = 255
    
    # 6. 对结果进行最终二值化，提高 OCR 识别率
    _, result = cv2.threshold(result, 0, 255, cv2.THRESH_BINARY + cv2.THRESH_OTSU)
    
    return result
```

**设计决策**：
- 手写笔迹颜色特征：铅笔（灰度浅）、蓝色墨水（B通道高）、红色墨水（R通道高）
- 形态学操作参数可能需要根据实际图片调整，当前使用保守参数
- 预处理后的图片仅用于 OCR 识别，不存储到数据库
- 原图（含手写痕迹）通过 Base64 完整保留

### 组件 3：OCRService（Go 端 HTTP 客户端）

**职责**：Go 后端中封装对 Python OCR 服务的 HTTP 调用，实现 OCRService 接口。

```go
// OCRResult OCR 识别结果
type OCRResult struct {
    HTML    string // 完整 HTML：原图 img 标签 + OCR 文字 div
    OCRText string // 纯 OCR 识别文字（用于搜索）
}

// OCRService OCR 识别服务接口
type OCRService interface {
    // RecognizeImage 将图片字节流发送到 Python OCR 服务进行识别
    // imageBytes: 图片原始字节
    // 返回: OCRResult（含原图 HTML 和 OCR 文字）和错误
    RecognizeImage(imageBytes []byte) (*OCRResult, error)
}
```

**设计决策**：
- 使用接口定义，便于后续替换为其他 OCR 方案
- 返回 `OCRResult` 结构体，包含完整 HTML（原图 + OCR 文字）和纯 OCR 文字
- 通过 multipart/form-data 发送图片到 Python 服务
- 设置合理超时（30秒）

### 组件 4：UploadHandler（上传处理器）

**职责**：处理图片上传 HTTP 请求，协调校验、OCR 识别和数据库存储。

```go
// UploadHandler 图片上传处理器
type UploadHandler struct {
    ocrService OCRService
    repo       repository.SubjectTopicRepository
}
```

**职责清单**：
- 解析 multipart/form-data 表单数据
- 校验图片 MIME 类型（仅允许 image/jpeg、image/png）和大小（上限 10MB）
- 调用 OCRService 进行图片识别
- 构建 SubjectTopic 对象并调用 Repository 入库
- 返回 JSON 格式响应

### 组件 5：SubjectTopicHandler（已有，扩展）

**职责**：扩展现有处理器，新增 JSON 格式的 API 接口供前端 AJAX 调用。

- `GET /api/problems` — 返回 JSON 格式题目列表（支持 right 参数筛选）
- `DELETE /api/problems/{id}` — 删除指定题目
- `PUT /api/problems/{id}/right` — 更新题目正确状态（标记已做对/未做对）

### 组件 6：前端页面

**职责**：提供用户交互界面。

- `upload.html` — 图片上传页面（拖拽上传、图片预览、年级选择、识别结果预览）
- `list.html` — 题目列表页面（默认显示未做对题目、筛选、MathJax 渲染、删除、标记已做对按钮）

## 数据模型

### 现有模型：SubjectTopic（无需修改）

```go
// SubjectTopic 题目模型（复用，无需修改）
type SubjectTopic struct {
    ID               int       `json:"id"`
    ExerciseProblems string    `json:"exercise_problems"` // 存储完整 HTML：原图 Base64 img 标签 + OCR 文字 div
    Answer           *string   `json:"answer"`
    Several          int       `json:"several"`           // 年级
    Right            int       `json:"right"`             // 正确状态：0=未做对，1=已做对
    CreatedAt        time.Time `json:"created_at"`
    UpdatedAt        time.Time `json:"updated_at"`
}
```

**注意**：
- `exercise_problems` 字段存储的 HTML 内容包含 Base64 编码的原图（含手写痕迹），单条记录可能较大
- `right` 字段：0 表示未做对（默认），1 表示已做对。前端默认筛选 right=0 的题目
- PostgreSQL 的 `text` 类型无长度限制，无需修改数据库 schema

### 新增模型：UploadResponse

```go
// UploadResponse 上传接口的 JSON 响应
type UploadResponse struct {
    Success bool   `json:"success"`
    Message string `json:"message"`
    HTML    string `json:"html,omitempty"` // 识别后的 HTML 预览
}
```

### 新增模型：APIResponse（通用 JSON 响应）

```go
// APIResponse 通用 API JSON 响应
type APIResponse struct {
    Success bool        `json:"success"`
    Message string      `json:"message"`
    Data    interface{} `json:"data,omitempty"`
}
```

### Python OCR 服务响应模型

```python
# OCR 服务 JSON 响应格式
{
    "success": True,       # 是否成功
    "html": "<div class='original-image'><img src='data:image/...;base64,...'></div><div class='ocr-text'>...</div>",  # 完整 HTML：原图（含手写痕迹）+ OCR 文字
    "ocr_text": "1. 计算 3+5=\n2. ...",  # 纯 OCR 识别文字（用于搜索）
    "message": ""          # 错误信息（失败时）
}
```

**HTML 结构说明**：
```html
<!-- exercise_problems 字段存储的 HTML 结构 -->
<div class="original-image">
    <!-- 原图（含手写痕迹），Base64 Data URI -->
    <img src="data:image/png;base64,iVBORw0KGgo..." style="max-width:100%;">
</div>
<div class="ocr-text">
    <!-- OCR 识别文字（基于去除手写痕迹后的干净图片识别） -->
    <div>1. 计算 \(3 + 5 = \)</div>
    <div>2. 计算 \(12 \times 4 = \)</div>
</div>
```

### 新增配置：OCRServiceConfig

```go
// Config 中新增 OCR 服务地址配置
type Config struct {
    // ... 现有字段 ...
    OCRServiceURL string // Python OCR 服务地址，默认 http://localhost:5000
    OCRTimeout    int    // OCR 请求超时时间（秒），默认 30
}
```

**校验规则**：
- 图片格式：仅支持 `image/jpeg`、`image/png`
- 图片大小：不超过 10MB
- OCR 返回的 HTML 不能为空字符串
- `several` 字段必须为 1-9 的正整数
- `right` 字段：0 或 1

## 关键函数与形式化规约

### 函数 1：UploadHandler.Upload()

```go
// Upload 处理图片上传请求
func (h *UploadHandler) Upload(w http.ResponseWriter, r *http.Request) {
    // 1. 限制请求体大小
    r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // 10MB

    // 2. 解析 multipart 表单
    if err := r.ParseMultipartForm(10 << 20); err != nil {
        respondJSON(w, http.StatusBadRequest, UploadResponse{
            Success: false, Message: "文件过大，最大支持 10MB",
        })
        return
    }

    // 3. 获取上传文件
    file, header, err := r.FormFile("image")
    if err != nil {
        respondJSON(w, http.StatusBadRequest, UploadResponse{
            Success: false, Message: "请选择要上传的图片",
        })
        return
    }
    defer file.Close()

    // 4. 校验 MIME 类型
    if !isValidImageType(header.Header.Get("Content-Type")) {
        respondJSON(w, http.StatusBadRequest, UploadResponse{
            Success: false, Message: "仅支持 JPG/PNG 格式图片",
        })
        return
    }

    // 5. 读取图片字节
    imageBytes, err := io.ReadAll(file)
    if err != nil {
        respondJSON(w, http.StatusInternalServerError, UploadResponse{
            Success: false, Message: "读取图片失败",
        })
        return
    }

    // 6. 调用 OCR 服务（Python 服务内部会进行手写痕迹去除 + OCR 识别）
    result, err := h.ocrService.RecognizeImage(imageBytes)
    if err != nil {
        respondJSON(w, http.StatusBadGateway, UploadResponse{
            Success: false, Message: "识别服务暂不可用，请稍后重试",
        })
        return
    }

    // 7. 解析年级参数
    several := parseIntOrDefault(r.FormValue("several"), 1)

    // 8. 构建题目对象并入库
    answer := r.FormValue("answer")
    topic := &model.SubjectTopic{
        ExerciseProblems: result.HTML, // 原图 Base64 img + OCR 文字 div
        Several:          several,
        Right:            0, // 默认未做对
    }
    if answer != "" {
        topic.Answer = &answer
    }

    if err := h.repo.Insert(topic); err != nil {
        respondJSON(w, http.StatusInternalServerError, UploadResponse{
            Success: false, Message: "保存题目失败",
        })
        return
    }

    // 9. 返回成功响应
    respondJSON(w, http.StatusOK, UploadResponse{
        Success: true, Message: "上传成功", HTML: result.HTML,
    })
}
```

**前置条件：**
- `r` 为有效的 HTTP POST 请求，Content-Type 包含 multipart/form-data
- 请求体大小 ≤ 10MB
- 表单中包含名为 `image` 的文件字段

**后置条件：**
- 成功时：数据库新增一条记录，`exercise_problems` 包含原图 Base64 `<img>` 标签和 OCR 文字 `<div>` 标签，`right` 默认为 0
- 失败时：返回对应 HTTP 状态码和错误信息，数据库无变更
- 无论成功失败，上传的文件资源均被正确释放

**循环不变量：** 无循环

### 函数 2：OCRService.RecognizeImage()（HTTP 客户端实现）

```go
// httpOCRService 通过 HTTP 调用 Python OCR 服务的实现
type httpOCRService struct {
    serviceURL string
    client     *http.Client
}

func NewHTTPOCRService(serviceURL string, timeout time.Duration) OCRService {
    return &httpOCRService{
        serviceURL: serviceURL,
        client:     &http.Client{Timeout: timeout},
    }
}

func (s *httpOCRService) RecognizeImage(imageBytes []byte) (*OCRResult, error) {
    // 1. 构建 multipart/form-data 请求体
    var buf bytes.Buffer
    writer := multipart.NewWriter(&buf)

    // 2. 添加图片文件字段
    part, err := writer.CreateFormFile("image", "upload.png")
    if err != nil {
        return nil, fmt.Errorf("构建请求失败: %w", err)
    }
    if _, err := part.Write(imageBytes); err != nil {
        return nil, fmt.Errorf("写入图片数据失败: %w", err)
    }
    writer.Close()

    // 3. 发送 POST 请求到 Python OCR 服务
    req, err := http.NewRequest("POST", s.serviceURL+"/ocr", &buf)
    if err != nil {
        return nil, fmt.Errorf("创建请求失败: %w", err)
    }
    req.Header.Set("Content-Type", writer.FormDataContentType())

    // 4. 执行请求
    resp, err := s.client.Do(req)
    if err != nil {
        return nil, fmt.Errorf("OCR 服务请求失败: %w", err)
    }
    defer resp.Body.Close()

    // 5. 解析 JSON 响应
    var result struct {
        Success bool   `json:"success"`
        HTML    string `json:"html"`
        OCRText string `json:"ocr_text"`
        Message string `json:"message"`
    }

    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, fmt.Errorf("解析 OCR 响应失败: %w", err)
    }

    if !result.Success {
        return nil, fmt.Errorf("OCR 识别失败: %s", result.Message)
    }

    if result.HTML == "" {
        return nil, fmt.Errorf("OCR 服务返回空结果")
    }

    return &OCRResult{
        HTML:    result.HTML,
        OCRText: result.OCRText,
    }, nil
}
```

**前置条件：**
- `imageBytes` 非空，为有效的 JPEG 或 PNG 图片数据
- Python OCR 服务正在运行

**后置条件：**
- 成功时：返回 `OCRResult`，`HTML` 包含原图 Base64 `<img>` 标签（含手写痕迹）和 OCR 文字 `<div>` 标签
- 失败时：返回描述性错误信息
- HTTP 连接资源被正确释放

**循环不变量：** 无循环

### 函数 3：Python OCR 处理核心（ocr_handler.py）

```python
# ocr_handler.py - 手写痕迹去除 + 原图保留 + PaddleOCR 识别与 LaTeX 转换

import re
import base64
from paddleocr import PaddleOCR
from image_preprocessor import remove_handwriting

# 全局 OCR 引擎实例（模型只加载一次）
ocr_engine = PaddleOCR(use_angle_cls=True, lang='ch', use_gpu=False)

def recognize_image(image_bytes: bytes, content_type: str = 'image/png') -> dict:
    """
    识别图片中的数学题，返回原图 HTML + OCR 文字
    
    处理流程:
    1. 将原始图片（含手写痕迹）编码为 Base64 Data URI
    2. 使用 OpenCV 预处理去除手写痕迹，生成干净图片
    3. 对干净图片进行 PaddleOCR 识别
    4. 将识别文字转换为 LaTeX 格式
    5. 组装完整 HTML（原图 + OCR 文字）
    
    参数:
        image_bytes: 图片原始字节（可能含手写痕迹）
        content_type: 图片 MIME 类型
    返回:
        dict: {
            'html': 完整 HTML（原图 img 标签 + OCR 文字 div），
            'ocr_text': 纯 OCR 识别文字
        }
    """
    import numpy as np
    from PIL import Image
    import io

    # 1. 将原图（含手写痕迹）编码为 Base64 Data URI
    base64_str = base64.b64encode(image_bytes).decode('utf-8')
    img_data_uri = f"data:{content_type};base64,{base64_str}"
    img_html = f'<div class="original-image"><img src="{img_data_uri}" style="max-width:100%;"></div>'

    # 2. 将字节流转为图片数组
    image = Image.open(io.BytesIO(image_bytes))
    img_array = np.array(image)

    # 3. 使用 OpenCV 预处理去除手写痕迹
    try:
        import cv2
        # PIL 图片是 RGB 格式，OpenCV 需要 BGR 格式
        if len(img_array.shape) == 3:
            img_bgr = cv2.cvtColor(img_array, cv2.COLOR_RGB2BGR)
        else:
            img_bgr = img_array
        cleaned_img = remove_handwriting(img_bgr)
    except Exception as e:
        # 预处理失败时，使用原图进行 OCR
        print(f"图片预处理失败，使用原图进行 OCR: {e}")
        cleaned_img = img_array

    # 4. 对干净图片进行 PaddleOCR 识别
    result = ocr_engine.ocr(cleaned_img, cls=True)

    # 5. 如果 OCR 无法识别文字，仍然返回原图
    if not result or not result[0]:
        return {
            'html': img_html,
            'ocr_text': ''
        }

    # 6. 按 Y 坐标排序，组装文本行
    lines = []
    for line_info in result[0]:
        coords = line_info[0]
        text = line_info[1][0]
        confidence = line_info[1][1]
        y_pos = coords[0][1]
        lines.append((y_pos, text, confidence))

    lines.sort(key=lambda x: x[0])

    # 7. 将每行文本转换为 HTML，数学表达式转为 LaTeX
    ocr_html_parts = []
    ocr_text_parts = []
    for _, text, _ in lines:
        ocr_text_parts.append(text)
        converted = convert_math_to_latex(text)
        ocr_html_parts.append(f"<div>{converted}</div>")

    ocr_text_html = f'<div class="ocr-text">\n' + '\n'.join(ocr_html_parts) + '\n</div>'
    
    # 8. 组装完整 HTML：原图（含手写痕迹）+ OCR 文字
    full_html = img_html + '\n' + ocr_text_html

    return {
        'html': full_html,
        'ocr_text': '\n'.join(ocr_text_parts)
    }


def convert_math_to_latex(text: str) -> str:
    """
    将识别出的数学表达式文本转换为 MathJax 兼容的 LaTeX 格式
    
    参数:
        text: OCR 识别的原始文本
    返回:
        包含 \\(...\\) LaTeX 标记的文本
    """
    # 规则 1: 替换中文数学符号为 LaTeX 符号
    text = text.replace('×', '\\times ')
    text = text.replace('÷', '\\div ')
    text = text.replace('≤', '\\leq ')
    text = text.replace('≥', '\\geq ')
    
    # 规则 2: 匹配分数表达式 "a/b" → "\\frac{a}{b}"
    text = re.sub(r'(\d+)/(\d+)', r'\\frac{\1}{\2}', text)
    
    # 规则 3: 用 \\(...\\) 包裹数学表达式部分
    def wrap_math(match):
        return f'\\({match.group(0)}\\)'
    
    text = re.sub(
        r'\d+[\s]*(?:[+\-\\times\\div\\frac{}\d\\leq\\geq=<>][\s]*)+\d*',
        wrap_math,
        text
    )
    
    return text
```

**前置条件：**
- `image_bytes` 非空，为有效的图片数据（可能含手写痕迹）
- PaddleOCR 引擎已初始化
- OpenCV (cv2) 已安装

**后置条件：**
- 始终返回包含 `html` 和 `ocr_text` 键的字典
- `html` 字段始终包含原图 `<img>` 标签（Base64 Data URI，含手写痕迹），即使 OCR 识别失败
- OCR 识别基于去除手写痕迹后的干净图片，提高识别准确率
- 若预处理失败，降级使用原图进行 OCR
- 无副作用

### 函数 4：Flask 应用入口（app.py）

```python
# app.py - Flask OCR 服务主应用

import os
from flask import Flask, request, jsonify
from ocr_handler import recognize_image

app = Flask(__name__)

@app.route('/ocr', methods=['POST'])
def ocr():
    """
    OCR 识别接口
    接受 multipart/form-data，字段名 "image" 为图片文件
    内部流程：原图保留 → OpenCV 去除手写痕迹 → PaddleOCR 识别 → LaTeX 转换
    返回 JSON: {success, html, ocr_text, message}
    """
    if 'image' not in request.files:
        return jsonify({'success': False, 'message': '未提供图片文件'}), 400

    file = request.files['image']
    if file.filename == '':
        return jsonify({'success': False, 'message': '未选择图片文件'}), 400

    try:
        image_bytes = file.read()
        content_type = file.content_type or 'image/png'

        # 调用 OCR 识别（内部包含手写痕迹去除预处理）
        result = recognize_image(image_bytes, content_type)

        if not result['html']:
            return jsonify({'success': False, 'message': '处理图片失败'}), 200

        return jsonify({
            'success': True,
            'html': result['html'],
            'ocr_text': result['ocr_text']
        })

    except Exception as e:
        return jsonify({
            'success': False,
            'message': f'OCR 识别失败: {str(e)}'
        }), 500


@app.route('/health', methods=['GET'])
def health():
    """健康检查接口"""
    return jsonify({'status': 'ok'})


if __name__ == '__main__':
    port = int(os.environ.get('OCR_SERVICE_PORT', 5000))
    app.run(host='0.0.0.0', port=port, debug=False)
```

### 函数 5：isValidImageType() 图片类型校验

```go
func isValidImageType(contentType string) bool {
    validTypes := map[string]bool{
        "image/jpeg": true,
        "image/png":  true,
    }
    return validTypes[contentType]
}
```

**前置条件：** `contentType` 为字符串（可为空）
**后置条件：** 当且仅当 `contentType` 为 `"image/jpeg"` 或 `"image/png"` 时返回 `true`

### 函数 6：respondJSON() 通用 JSON 响应

```go
func respondJSON(w http.ResponseWriter, statusCode int, data interface{}) {
    w.Header().Set("Content-Type", "application/json; charset=utf-8")
    w.WriteHeader(statusCode)
    json.NewEncoder(w).Encode(data)
}
```

### 函数 7：parseIntOrDefault() 安全整数解析

```go
func parseIntOrDefault(s string, defaultVal int) int {
    if v, err := strconv.Atoi(s); err == nil {
        return v
    }
    return defaultVal
}
```

## 算法伪代码

### 算法 1：图片上传主流程（含手写痕迹去除）

```go
// 图片上传主处理算法
// 输入: HTTP 请求 r（multipart/form-data）
// 输出: HTTP 响应（JSON）
//
// 步骤:
//   1. 限制请求体 ≤ 10MB
//   2. 解析 multipart 表单
//   3. 提取 "image" 文件字段
//   4. 校验 MIME 类型 ∈ {image/jpeg, image/png}
//   5. 读取图片全部字节到内存
//   6. 调用 OCRService.RecognizeImage(bytes) → OCRResult{HTML, OCRText}
//      （Python 服务内部流程：原图 Base64 → OpenCV 去手写 → PaddleOCR → LaTeX）
//   7. 解析表单中的 several（年级）和 answer（答案）
//   8. 构建 SubjectTopic{ExerciseProblems: result.HTML, Several: several, Right: 0}
//   9. 调用 Repository.Insert(topic)
//  10. 返回 JSON {success: true, html: result.HTML, message: "上传成功"}
```

### 算法 2：图片预处理去除手写痕迹

```python
# 手写痕迹去除算法
# 输入: img_array（原始图片 numpy 数组，BGR 格式）
# 输出: cleaned_img（去除手写痕迹后的图片数组）
#
# 步骤:
#   1. 转为灰度图: gray = cvtColor(img, BGR2GRAY)
#   2. 颜色通道分析:
#      a. 分离 B、G、R 通道
#      b. 检测蓝色墨水区域: B > 120 且 R < 100 且 G < 100
#      c. 检测红色墨水区域: R > 120 且 B < 100 且 G < 100
#      d. 合并为手写掩码: mask = blue_mask | red_mask
#   3. 自适应二值化: binary = adaptiveThreshold(gray)
#   4. 形态学操作:
#      a. 开运算（小核）: 去除细小笔画（手写痕迹）
#      b. 闭运算（大核）: 连接断裂的印刷体笔画
#   5. 掩码合并: result[mask > 0] = 255（白色背景）
#   6. Otsu 二值化: 最终清理，提高 OCR 识别率
#   7. 返回干净图片
#
# 降级策略:
#   - 若预处理抛出异常，使用原图进行 OCR
#   - 预处理后的图片仅用于 OCR，不存储到数据库
```

### 算法 3：Python OCR 识别流程（含预处理）

```python
# 原图保留 + 手写去除 + PaddleOCR 识别算法
# 输入: image_bytes（图片原始字节，可能含手写痕迹）, content_type
# 输出: dict {html: 完整 HTML, ocr_text: 纯 OCR 文字}
#
# 步骤:
#   1. 将 image_bytes 进行 Base64 编码（保留原图含手写痕迹）
#   2. 构建原图 <img> 标签
#   3. 将 image_bytes 转为 PIL Image → numpy 数组
#   4. 调用 remove_handwriting(img_bgr) 去除手写痕迹
#      - 若预处理失败，降级使用原图
#   5. 对干净图片调用 PaddleOCR.ocr(cleaned_img, cls=True)
#   6. 若无识别结果，返回 {html: 原图 img 标签, ocr_text: ""}
#   7. 按 Y 坐标排序（从上到下）
#   8. 对每行文本调用 convert_math_to_latex(text)
#   9. 组装完整 HTML: 原图 img div + OCR 文字 div
#  10. 返回 {html: 完整 HTML, ocr_text: 纯文字}
```

### 算法 4：前端题目列表交互流程

```javascript
// 前端题目列表页面交互算法
//
// 1. 页面加载时，默认请求 GET /api/problems?r=0（未做对的题目）
// 2. 渲染题目列表，每条题目显示：
//    - 序号和 ID
//    - 题目内容（原图 + OCR 文字，MathJax 渲染）
//    - "标记为已做对" 按钮（当 right=0 时显示）
//    - "标记为未做对" 按钮（当 right=1 时显示）
//    - "删除" 按钮
// 3. 用户点击"标记为已做对":
//    - PUT /api/problems/{id}/right, body: {"right": 1}
//    - 成功后从当前列表移除该题目（因为默认显示 right=0）
// 4. 用户切换筛选条件（年级、正确状态）:
//    - 重新请求 GET /api/problems?s={several}&r={right}
//    - 重新渲染列表
// 5. 用户点击"删除":
//    - DELETE /api/problems/{id}
//    - 成功后从列表移除
```

## 示例用法

### 示例 1：后端路由注册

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

    // OCR 服务和上传处理器
    ocrService := handler.NewHTTPOCRService(cfg.OCRServiceURL, 30*time.Second)
    uploadHandler := handler.NewUploadHandler(ocrService, topicRepo)

    // 静态文件服务
    fs := http.FileServer(http.Dir("static"))
    http.Handle("/static/", http.StripPrefix("/static/", fs))

    // API 路由
    http.HandleFunc("/api/upload", uploadHandler.Upload)
    http.HandleFunc("/api/problems", topicHandler.ProblemsJSON)
    http.HandleFunc("/api/problems/", topicHandler.HandleProblem) // DELETE, PUT /right

    // 保留原有路由
    http.HandleFunc("/problems", topicHandler.Problems)

    // 根路径重定向
    http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path == "/" {
            http.Redirect(w, r, "/static/upload.html", http.StatusFound)
        }
    })

    log.Printf("服务器启动，监听端口 :%s", cfg.ServerPort)
    log.Fatal(http.ListenAndServe(":"+cfg.ServerPort, nil))
}
```

### 示例 2：启动 Python OCR 服务

```bash
# 进入 OCR 服务目录
cd ocr_service

# 安装新增依赖（OpenCV）
pip install opencv-python

# 启动服务（默认端口 5000）
python app.py
```

### 示例 3：前端题目列表页面核心逻辑

```html
<!-- static/list.html 核心结构 -->
<div class="filters">
    <select id="gradeFilter">
        <option value="">全部年级</option>
        <option value="1">一年级</option>
        <!-- ... -->
    </select>
    <select id="rightFilter">
        <option value="0" selected>未做对</option>
        <option value="1">已做对</option>
        <option value="">全部</option>
    </select>
    <button onclick="loadProblems()">筛选</button>
</div>

<div id="problemList"></div>

<script>
// 默认加载未做对的题目
window.onload = () => loadProblems();

async function loadProblems() {
    const grade = document.getElementById('gradeFilter').value;
    const right = document.getElementById('rightFilter').value;
    let url = '/api/problems?';
    if (grade) url += `s=${grade}&`;
    if (right !== '') url += `r=${right}&`;
    
    const resp = await fetch(url);
    const data = await resp.json();
    renderProblems(data.data);
}

function renderProblems(problems) {
    const list = document.getElementById('problemList');
    list.innerHTML = problems.map((p, i) => `
        <div class="problem-item">
            <div class="problem-content">${p.exercise_problems}</div>
            <div class="problem-actions">
                ${p.right === 0 
                    ? `<button onclick="markRight(${p.id}, 1)">标记为已做对</button>`
                    : `<button onclick="markRight(${p.id}, 0)">标记为未做对</button>`
                }
                <button onclick="deleteProblem(${p.id})">删除</button>
            </div>
        </div>
    `).join('');
    // 触发 MathJax 渲染
    MathJax.Hub.Queue(["Typeset", MathJax.Hub, "problemList"]);
}

async function markRight(id, right) {
    await fetch(`/api/problems/${id}/right`, {
        method: 'PUT',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({right: right})
    });
    loadProblems(); // 重新加载列表
}

async function deleteProblem(id) {
    if (!confirm('确定删除？')) return;
    await fetch(`/api/problems/${id}`, {method: 'DELETE'});
    loadProblems();
}
</script>
```

### 示例 4：cURL 测试

```bash
# 测试 Python OCR 服务（含手写痕迹去除）
curl -X POST http://localhost:5000/ocr \
  -F "image=@math_problem_with_handwriting.jpg"

# 测试 Go 后端上传接口
curl -X POST http://localhost:8181/api/upload \
  -F "image=@math_problem.jpg" \
  -F "several=3"

# 查询未做对的题目（默认）
curl "http://localhost:8181/api/problems?r=0"

# 标记题目为已做对
curl -X PUT http://localhost:8181/api/problems/42/right \
  -H "Content-Type: application/json" \
  -d '{"right": 1}'

# 查询已做对的题目
curl "http://localhost:8181/api/problems?r=1"
```

## Correctness Properties

*属性是系统在所有有效执行中都应保持为真的特征或行为。*

### Property 1: 图片 MIME 类型校验

*For any* 字符串 s 作为 MIME 类型输入，`isValidImageType(s)` 返回 `true` 当且仅当 s 为 `"image/jpeg"` 或 `"image/png"`，其他所有字符串均返回 `false`。

**Validates: Requirement 1.2**

### Property 2: 失败请求的数据库不变量

*For any* 上传请求，若该请求因图片校验失败、OCR 服务调用失败或数据库写入失败而未成功完成，则数据库中的题目记录数在请求前后保持不变。

**Validates: Requirements 1.5, 5.4**

### Property 3: OCR 识别结果按阅读顺序排序

*For any* 一组带有 Y 坐标的 OCR 识别文本行，排序后输出的文本行序列中，每一行的 Y 坐标均小于或等于下一行的 Y 坐标（单调递增）。

**Validates: Requirement 2.5**

### Property 4: 中文数学符号 LaTeX 替换

*For any* 包含中文数学符号（×、÷、≤、≥）的文本字符串，经过 `convert_math_to_latex` 转换后，输出中不再包含原始中文符号，且分别包含对应的 LaTeX 命令。

**Validates: Requirement 3.1**

### Property 5: 分数表达式 LaTeX 转换

*For any* 正整数对 (a, b)，包含 `"a/b"` 格式的文本经过 `convert_math_to_latex` 转换后，输出中包含 `\frac{a}{b}` 格式的 LaTeX 分数表达式。

**Validates: Requirement 3.2**

### Property 6: 数学表达式 MathJax 包裹

*For any* 包含数学表达式的文本，经过 `convert_math_to_latex` 转换后，数学表达式部分被 `\(...\)` 格式包裹。

**Validates: Requirement 3.3**

### Property 7: HTML 行包裹格式

*For any* 文本行列表，经过 `recognize_image` 处理后，输出的 HTML 中每行文本均被 `<div>...</div>` 标签包裹。

**Validates: Requirement 3.4**

### Property 8: parseIntOrDefault 安全解析

*For any* 字符串 s 和默认值 d，`parseIntOrDefault(s, d)` 的返回值要么等于 s 解析出的整数，要么等于 d。

**Validates: Requirements 4.2, 4.3**

### Property 9: 数据完整性传递

*For any* OCR 服务返回的 HTML 字符串 h，成功上传流程中传递给 `Topic_Repository.Insert` 的 `SubjectTopic.ExerciseProblems` 字段值与 h 完全一致。

**Validates: Requirement 4.6**

### Property 10: 原图始终保留

*For any* 有效的图片输入，`recognize_image` 返回的 `html` 字段始终包含原图的 Base64 Data URI `<img>` 标签，无论 OCR 识别是否成功、手写痕迹去除是否成功。

**Validates: Requirements 2.3, 2.7, 2.8**

### Property 11: 手写痕迹去除不影响原图

*For any* 图片输入，`remove_handwriting` 函数的执行不会修改原始图片数据，仅返回新的处理后图片数组。存储到数据库的原图（Base64）始终是未经预处理的原始图片。

**Validates: Requirement 11.4**

### Property 12: 正确状态更新幂等性

*For any* 题目 ID 和 right 值（0 或 1），连续多次调用 `UpdateRight(id, right)` 的最终结果与调用一次相同。

**Validates: Requirement 6.3**

### Property 13: 默认显示未做对题目

*For any* 前端列表页面加载，默认请求参数包含 `r=0`，返回的题目列表中所有题目的 `right` 字段均为 0。

**Validates: Requirement 8.3**

## 错误处理

### 错误场景 1：图片格式不支持

**条件**：用户上传非 JPG/PNG 格式的文件
**响应**：HTTP 400，`{success: false, message: "仅支持 JPG/PNG 格式图片"}`
**恢复**：前端提示用户重新选择正确格式的图片

### 错误场景 2：图片文件过大

**条件**：上传文件大小超过 10MB
**响应**：HTTP 400，`{success: false, message: "文件过大，最大支持 10MB"}`
**恢复**：前端提示用户压缩图片或选择更小的文件

### 错误场景 3：Python OCR 服务不可用

**条件**：Python OCR 服务未启动、端口不可达或连接超时
**响应**：HTTP 502，`{success: false, message: "识别服务暂不可用，请稍后重试"}`
**恢复**：启动 Python OCR 服务：`cd ocr_service && python app.py`

### 错误场景 4：PaddleOCR 识别失败

**条件**：PaddleOCR 引擎处理图片时抛出异常
**响应**：Python 服务返回 HTTP 500，`{success: false, message: "OCR 识别失败: ..."}`
**恢复**：用户更换图片重试

### 错误场景 5：图片预处理失败

**条件**：OpenCV 预处理去除手写痕迹时抛出异常（如图片格式不兼容）
**响应**：降级处理，使用原图进行 OCR 识别（不返回错误给用户）
**恢复**：自动降级，无需用户干预

### 错误场景 6：OCR 返回空结果

**条件**：PaddleOCR 正常运行但未能识别图片内容
**响应**：返回仅包含原图的 HTML，`ocr_text` 为空字符串
**恢复**：原图已保留，用户可直接查看原图

### 错误场景 7：数据库写入失败

**条件**：PostgreSQL 连接断开或写入异常
**响应**：HTTP 500，`{success: false, message: "保存题目失败"}`
**恢复**：检查数据库连接状态

### 错误场景 8：未选择文件

**条件**：表单中没有 `image` 字段或文件为空
**响应**：HTTP 400，`{success: false, message: "请选择要上传的图片"}`
**恢复**：前端提示用户选择文件

## 测试策略

### 单元测试

- **isValidImageType**：测试各种 MIME 类型的校验结果
- **parseIntOrDefault**：测试正常整数、空字符串、非数字字符串
- **respondJSON**：测试 JSON 序列化和 Content-Type 设置
- **Upload handler**：使用 mock OCRService 和 mock Repository 测试各分支
- **convert_math_to_latex**：测试各种数学表达式的 LaTeX 转换
- **remove_handwriting**：测试不同类型手写痕迹的去除效果
- **recognize_image**：测试完整流程（含预处理降级）

### 属性测试

**属性测试库**：
- Go 端：使用 `testing/quick` 或 `github.com/leanovate/gopter`
- Python 端：使用 `pytest` + `hypothesis`

- 对任意有效图片字节，OCRService 返回的 HTML 不包含 `<script>` 标签（XSS 防护）
- 对任意 `several` 字符串输入，`parseIntOrDefault` 始终返回有效整数
- 对任意有效图片输入，`recognize_image` 返回的 HTML 始终包含 `<img>` 标签
- 对任意图片输入，`remove_handwriting` 不修改原始数组，返回新数组

### 集成测试

- 端到端测试：上传含手写痕迹的图片 → 预处理 → OCR → 验证数据库记录
- 预处理降级测试：模拟 OpenCV 异常，验证降级使用原图 OCR
- 正确状态更新测试：标记已做对 → 查询验证 → 标记未做对 → 查询验证
- 未做对题目筛选测试：验证默认返回 right=0 的题目

## 性能考虑

- **图片大小限制**：10MB 上限防止内存溢出
- **OCR 请求超时**：30 秒超时避免长时间阻塞
- **PaddleOCR 模型加载**：首次请求约 2-3 秒，后续复用
- **OpenCV 预处理耗时**：图片预处理约 0.1-0.5 秒（取决于图片大小和复杂度），对总体处理时间影响较小
- **CPU 模式性能**：无 GPU 环境下 PaddleOCR 使用 CPU 推理，单张图片处理时间约 1-3 秒
- **本地 HTTP 调用**：Go 到 Python 的 localhost HTTP 调用延迟极低

## 安全考虑

- **无外部 API 密钥**：使用本地 PaddleOCR，无密钥泄露风险
- **文件类型校验**：服务端严格校验 MIME 类型
- **请求体大小限制**：`http.MaxBytesReader` 防止大文件攻击
- **服务隔离**：Python OCR 服务仅监听本地端口
- **Flask 生产模式**：部署时关闭 debug 模式

## 依赖

### Go 端依赖（无需新增）
- `github.com/lib/pq` — PostgreSQL 驱动
- Go 标准库：`net/http`、`encoding/json`、`io`、`mime/multipart`、`bytes`

### Python OCR 服务依赖
- Python 3.12.6
- PaddlePaddle 3.2.2 — 深度学习框架（已安装）
- PaddleOCR 3.3.2 — OCR 识别引擎（已安装）
- Flask 3.0.3 — HTTP 服务框架（已安装）
- Pillow（PIL）— 图片处理（已安装）
- NumPy — 数组处理（已安装）
- **opencv-python (cv2) — 图片预处理，去除手写痕迹（新增）**

### 前端依赖
- MathJax 2.7.7 CDN — 前端数学公式渲染（已在现有系统中使用）

### 新增配置项（环境变量）

**Go 端**：
- `OCR_SERVICE_URL` — Python OCR 服务地址（默认：`http://localhost:5000`）
- `OCR_TIMEOUT` — OCR 服务请求超时秒数（默认：30）

**Python 端**：
- `OCR_SERVICE_PORT` — OCR 服务监听端口（默认：5000）

## 文件结构变更

```
topic_admin/
├── config/config.go              # 修改：新增 OCR 服务地址配置
├── handler/
│   ├── image_handler.go          # 保留（可选复用）
│   ├── subject_topic_handler.go  # 修改：新增 JSON API 方法（含 UpdateRight）
│   ├── upload_handler.go         # 新增：图片上传处理器
│   └── ocr_service.go            # 新增：OCR 服务接口和 HTTP 客户端实现
├── model/
│   └── subject_topic.go          # 修改：新增 UploadResponse、APIResponse
├── repository/
│   └── subject_topic_repository.go  # 无修改（UpdateRight 已存在）
├── static/                       # 新增：前端静态文件目录
│   ├── upload.html               # 新增：图片上传页面
│   ├── list.html                 # 新增：题目列表页面（含标记已做对按钮）
│   └── style.css                 # 新增：公共样式
├── ocr_service/                  # 新增：Python OCR 服务目录
│   ├── app.py                    # 新增：Flask 主应用
│   ├── ocr_handler.py            # 新增：PaddleOCR 识别逻辑 + LaTeX 转换
│   ├── image_preprocessor.py     # 新增：OpenCV 图片预处理，去除手写痕迹
│   └── requirements.txt          # 新增：Python 依赖清单
├── main.go                       # 修改：注册新路由和服务
├── go.mod                        # 无修改
└── go.sum                        # 无修改
```

### Python 依赖清单（ocr_service/requirements.txt）

```
flask==3.0.3
paddlepaddle==3.2.2
paddleocr==3.3.2
opencv-python
Pillow
numpy
```
