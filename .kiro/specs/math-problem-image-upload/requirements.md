# 需求文档

## 简介

本文档定义了数学错题管理系统（`topic_admin`）新增"图片上传 → 手写痕迹去除 → 原图保留 + OCR 识别 → HTML 存储 → 前端展示"功能的需求。用户通过浏览器上传数学题图片（现场拍摄的照片，可能含有学生手写答题痕迹），系统通过 Go 后端调用独立的 Python OCR 服务（Flask + PaddleOCR + OpenCV）进行处理：首先使用 OpenCV 对图片进行预处理去除手写笔迹，然后将原图（含手写痕迹）以 Base64 Data URI 嵌入 HTML `<img>` 标签完整保留，同时使用 PaddleOCR 对预处理后的干净图片进行文字识别作为辅助搜索内容，将数学表达式转换为 LaTeX 格式，两者组装为完整 HTML 存入 PostgreSQL 数据库的 `exercise_problems` 字段。前端直接展示原图，OCR 文字中的数学公式通过 MathJax 渲染。此外，系统支持对已做对的题目进行标记，默认显示未做对的题目列表，方便用户复习。

## 术语表

- **Upload_Handler**：Go 后端的图片上传处理器，负责接收图片、协调校验与 OCR 识别、存储结果
- **OCR_Service**：Go 端封装的 OCR 服务客户端接口，通过 HTTP 调用 Python OCR 服务
- **Python_OCR_Service**：独立运行的 Python Flask 服务，使用 OpenCV 预处理 + PaddleOCR 进行图片文字识别
- **Image_Preprocessor**：Python OCR 服务中的图片预处理模块，使用 OpenCV 去除手写痕迹
- **LaTeX_Converter**：Python OCR 服务中的规则引擎模块，将识别出的数学表达式文本转换为 LaTeX 格式
- **Topic_Repository**：数据库访问层，负责题目数据的增删改查操作
- **Static_File_Server**：Go 的 `http.FileServer`，提供前端静态页面服务
- **Upload_Page**：前端图片上传页面（`upload.html`），支持拖拽上传、预览、年级选择
- **List_Page**：前端题目列表页面（`list.html`），支持筛选、分页、删除、标记已做对
- **MathJax**：前端数学公式渲染库（版本 2.7.7），使用 `\(...\)` 行内公式格式
- **SubjectTopic**：题目数据模型，`exercise_problems` 字段存储完整 HTML 内容（原图 Base64 `<img>` 标签 + OCR 文字 `<div>` 标签），`right` 字段存储正确状态（0=未做对，1=已做对）

## 需求

### 需求 1：图片上传与校验

**用户故事：** 作为用户，我希望上传数学题图片并获得格式和大小的即时校验反馈，以便确保只有有效的图片被提交处理。

#### 验收标准

1. WHEN 用户提交包含图片文件的 multipart/form-data 请求时，THE Upload_Handler SHALL 解析表单并提取图片文件
2. WHEN 上传图片的 MIME 类型不属于 image/jpeg 或 image/png 时，THE Upload_Handler SHALL 返回 HTTP 400 响应，JSON 消息为"仅支持 JPG/PNG 格式图片"
3. WHEN 上传图片的文件大小超过 10MB 时，THE Upload_Handler SHALL 返回 HTTP 400 响应，JSON 消息为"文件过大，最大支持 10MB"
4. WHEN 请求中未包含 image 文件字段或文件为空时，THE Upload_Handler SHALL 返回 HTTP 400 响应，JSON 消息为"请选择要上传的图片"
5. WHEN 图片校验失败时，THE Upload_Handler SHALL 确保数据库中无新增记录

### 需求 2：原图保留与 OCR 文字辅助识别

**用户故事：** 作为用户，我希望上传的数学题图片能被完整保留（含手写痕迹），同时 OCR 识别的文字作为辅助内容一起存储，以便示意图不丢失且文字内容可搜索。

#### 验收标准

1. WHEN 图片校验通过后，THE Upload_Handler SHALL 调用 OCR_Service 将图片字节流发送到 Python_OCR_Service 进行处理
2. WHEN OCR_Service 向 Python_OCR_Service 发送图片时，THE OCR_Service SHALL 使用 multipart/form-data 格式传输图片文件
3. WHEN Python_OCR_Service 接收到图片时，THE Python_OCR_Service SHALL 将原图（含手写痕迹）编码为 Base64 Data URI 并嵌入 `<img>` 标签，确保原图完整保留
4. WHEN Python_OCR_Service 接收到图片时，THE Python_OCR_Service SHALL 先调用 Image_Preprocessor 对图片进行预处理去除手写痕迹，再使用 PaddleOCR 引擎对预处理后的干净图片进行文字识别
5. WHEN PaddleOCR 返回识别结果时，THE Python_OCR_Service SHALL 按文本行的 Y 坐标从上到下排序，保持原始阅读顺序
6. WHEN 处理完成后，THE Python_OCR_Service SHALL 返回 JSON 响应，包含 `success: true`、`html`（原图 img 标签 + OCR 文字 div）和 `ocr_text`（纯 OCR 文字）
7. WHEN 图片中未能识别出文字内容时，THE Python_OCR_Service SHALL 仍然返回包含原图 `<img>` 标签的 HTML，`ocr_text` 为空字符串
8. THE Python_OCR_Service SHALL 确保返回的 HTML 中原图 `<img>` 标签始终存在，即使 OCR 识别失败或手写痕迹去除失败

### 需求 3：数学表达式 LaTeX 转换

**用户故事：** 作为用户，我希望识别出的数学表达式能被正确转换为 LaTeX 格式，以便前端能通过 MathJax 正确渲染数学公式。

#### 验收标准

1. WHEN 识别文本中包含中文数学符号（×、÷、≤、≥）时，THE LaTeX_Converter SHALL 将其分别替换为对应的 LaTeX 命令（\times、\div、\leq、\geq）
2. WHEN 识别文本中包含分数表达式（如 a/b）时，THE LaTeX_Converter SHALL 将其转换为 LaTeX 分数格式 \frac{a}{b}
3. WHEN 识别文本中包含数学表达式时，THE LaTeX_Converter SHALL 使用 `\(...\)` 格式包裹数学表达式，确保与 MathJax 2.7.7 兼容
4. WHEN 转换完成后，THE Python_OCR_Service SHALL 将每行文本用 `<div>` 标签包裹并组装为完整 HTML 片段

### 需求 4：题目数据存储

**用户故事：** 作为用户，我希望识别后的题目内容能被持久化存储到数据库，以便后续查看和管理。

#### 验收标准

1. WHEN OCR 处理成功返回 HTML 内容后，THE Upload_Handler SHALL 构建 SubjectTopic 对象，将完整 HTML（原图 img 标签 + OCR 文字 div）写入 exercise_problems 字段
2. WHEN 上传请求中包含有效的 several（年级）参数时，THE Upload_Handler SHALL 将该值设置为题目的年级字段
3. WHEN 上传请求中未提供 several 参数或参数无效时，THE Upload_Handler SHALL 将年级字段默认设置为 1
4. WHEN 题目对象构建完成后，THE Upload_Handler SHALL 调用 Topic_Repository 将题目插入数据库，right 字段默认为 0（未做对）
5. WHEN 数据库写入成功后，THE Upload_Handler SHALL 返回 HTTP 200 响应，JSON 中包含 `success: true`、成功消息和识别后的 HTML 预览
6. THE Upload_Handler SHALL 确保数据库中存储的 exercise_problems 字段值与 OCR 返回的 HTML 内容完全一致

### 需求 5：错误处理与服务容错

**用户故事：** 作为用户，我希望在各种异常情况下获得清晰的错误提示，以便了解问题原因并采取相应措施。

#### 验收标准

1. WHEN Python_OCR_Service 不可达或连接超时时，THE Upload_Handler SHALL 返回 HTTP 502 响应，JSON 消息为"识别服务暂不可用，请稍后重试"
2. WHEN Python_OCR_Service 返回识别失败（success: false）时，THE Upload_Handler SHALL 返回 HTTP 502 响应并附带错误信息
3. WHEN 数据库写入失败时，THE Upload_Handler SHALL 返回 HTTP 500 响应，JSON 消息为"保存题目失败"
4. WHEN OCR 服务调用失败或数据库写入失败时，THE Upload_Handler SHALL 确保数据库中无新增记录
5. THE OCR_Service SHALL 为 HTTP 请求设置 30 秒超时，避免长时间阻塞
6. WHEN 处理完成后（无论成功或失败），THE Upload_Handler SHALL 确保上传文件和 HTTP 响应体等资源被正确释放

### 需求 6：JSON API 接口

**用户故事：** 作为前端开发者，我希望后端提供 JSON 格式的 RESTful API，以便前端通过 AJAX 调用实现动态交互。

#### 验收标准

1. WHEN 前端发送 GET /api/problems 请求时，THE Upload_Handler SHALL 返回 JSON 格式的题目列表，支持 several（年级）和 right（正确状态）筛选参数
2. WHEN 前端发送 DELETE /api/problems/{id} 请求时，THE Upload_Handler SHALL 删除指定 ID 的题目并返回操作结果
3. WHEN 前端发送 PUT /api/problems/{id}/right 请求时，THE Upload_Handler SHALL 更新指定题目的正确状态（0=未做对，1=已做对）并返回操作结果
4. THE Upload_Handler SHALL 对所有 API 响应设置 Content-Type 为 application/json; charset=utf-8

### 需求 7：前端上传页面

**用户故事：** 作为用户，我希望通过直观的上传页面提交数学题图片，以便方便快捷地完成题目录入。

#### 验收标准

1. WHEN 用户访问上传页面时，THE Upload_Page SHALL 显示图片上传区域、年级选择下拉框和上传按钮
2. WHEN 用户将图片文件拖拽到上传区域时，THE Upload_Page SHALL 接受该文件并显示图片预览
3. WHEN 用户通过点击方式选择图片文件时，THE Upload_Page SHALL 接受该文件并显示图片预览
4. WHEN 用户选择的文件类型不是 JPG 或 PNG 时，THE Upload_Page SHALL 阻止提交并提示用户选择正确格式
5. WHEN 用户选择的文件大小超过 10MB 时，THE Upload_Page SHALL 阻止提交并提示用户文件过大
6. WHEN 上传成功并返回识别结果时，THE Upload_Page SHALL 在页面中展示识别后的 HTML 内容（原图 + OCR 文字），并触发 MathJax 重新渲染数学公式
7. WHEN 上传失败时，THE Upload_Page SHALL 显示后端返回的错误消息

### 需求 8：前端题目列表页面

**用户故事：** 作为用户，我希望查看和管理已录入的数学题目，默认看到未做对的题目，以便有针对性地进行复习。

#### 验收标准

1. WHEN 用户访问列表页面时，THE List_Page SHALL 加载并显示题目列表，每条题目包含序号、题目内容和操作按钮
2. WHEN 题目内容包含 LaTeX 数学公式时，THE List_Page SHALL 使用 MathJax 正确渲染数学公式
3. WHEN 用户访问列表页面时，THE List_Page SHALL 默认筛选并显示未做对的题目（right=0）
4. WHEN 用户使用筛选条件（年级、正确状态）时，THE List_Page SHALL 根据条件过滤并重新加载题目列表
5. WHEN 用户点击"标记为已做对"按钮时，THE List_Page SHALL 发送 PUT /api/problems/{id}/right 请求将 right 更新为 1，成功后从当前未做对列表中移除该题目
6. WHEN 用户查看已做对的题目时，THE List_Page SHALL 显示"标记为未做对"按钮，点击后将 right 更新为 0
7. WHEN 用户点击删除按钮时，THE List_Page SHALL 发送删除请求并在成功后从列表中移除该题目

### 需求 9：静态文件服务与路由

**用户故事：** 作为用户，我希望通过浏览器直接访问前端页面，以便无需额外配置即可使用系统。

#### 验收标准

1. THE Static_File_Server SHALL 通过 /static/ 路径前缀提供 static 目录下的所有静态文件
2. WHEN 用户访问根路径 / 时，THE Static_File_Server SHALL 重定向到上传页面 /static/upload.html
3. THE Static_File_Server SHALL 保留原有的 /problems 路由，确保向后兼容

### 需求 10：Python OCR 服务部署

**用户故事：** 作为系统管理员，我希望 Python OCR 服务能独立运行并提供健康检查接口，以便监控服务状态。

#### 验收标准

1. THE Python_OCR_Service SHALL 作为独立进程运行，监听通过环境变量 OCR_SERVICE_PORT 配置的端口（默认 5000）
2. THE Python_OCR_Service SHALL 提供 GET /health 健康检查接口，返回 HTTP 200 和 JSON `{"status": "ok"}`
3. THE Python_OCR_Service SHALL 在首次请求时加载 PaddleOCR 模型，后续请求复用已加载的模型实例
4. THE Python_OCR_Service SHALL 使用 CPU 模式运行 PaddleOCR，无需 GPU 环境

### 需求 11：拍照图片手写痕迹去除

**用户故事：** 作为用户，我上传的数学题图片是现场拍摄的照片，上面有学生写过的答题痕迹（铅笔、蓝色墨水、红色墨水），我希望系统能自动去除这些手写痕迹后再进行 OCR 识别，以提高识别准确率。

#### 验收标准

1. WHEN Python_OCR_Service 接收到图片时，THE Image_Preprocessor SHALL 在 OCR 识别之前对图片进行预处理，去除手写痕迹
2. WHEN 图片中包含铅笔手写痕迹（灰度值较浅）时，THE Image_Preprocessor SHALL 通过自适应二值化和形态学操作识别并去除这些浅色笔迹
3. WHEN 图片中包含蓝色墨水手写痕迹时，THE Image_Preprocessor SHALL 通过 BGR 颜色通道分离检测蓝色区域（B通道高、R和G通道低）并将其替换为白色背景
4. WHEN 图片中包含红色墨水手写痕迹时，THE Image_Preprocessor SHALL 通过 BGR 颜色通道分离检测红色区域（R通道高、B和G通道低）并将其替换为白色背景
5. WHEN 预处理完成后，THE Image_Preprocessor SHALL 返回去除手写痕迹后的干净图片，用于后续 PaddleOCR 识别
6. WHEN 图片预处理过程中发生异常时，THE Python_OCR_Service SHALL 降级使用原图进行 OCR 识别，不向用户返回错误
7. THE Python_OCR_Service SHALL 确保存储到数据库的原图（Base64 Data URI）是未经预处理的原始图片（含手写痕迹），预处理后的图片仅用于 OCR 识别
8. THE Python_OCR_Service SHALL 使用 OpenCV (cv2) 库进行图片预处理，该库需要作为新增依赖安装（pip install opencv-python）
