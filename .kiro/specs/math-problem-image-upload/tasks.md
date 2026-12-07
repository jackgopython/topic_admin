# 实现计划：数学题图片上传转HTML入库（math-problem-image-upload）

## 概述

按照设计文档，分步实现"图片上传 → 手写痕迹去除 → 原图保留 + OCR 识别 → HTML 存储 → 前端展示"完整链路。Go 后端负责上传校验、路由、数据库操作；Python OCR 服务负责图片预处理和文字识别；前端提供上传和列表页面。

## 任务

- [x] 1. Python OCR 服务：基础框架与图片预处理
  - [x] 1.1 创建 `ocr_service/` 目录，编写 `requirements.txt` 依赖清单
    - 包含 flask、paddlepaddle、paddleocr、opencv-python、Pillow、numpy
    - _需求: 10.1, 10.4, 11.8_

  - [x] 1.2 实现 `ocr_service/image_preprocessor.py` 图片预处理模块
    - 实现 `remove_handwriting(img_array)` 函数
    - 使用 OpenCV 灰度化、颜色通道分离（蓝色/红色墨水检测）、自适应二值化、形态学操作
    - 去除铅笔、蓝色墨水、红色墨水手写痕迹
    - _需求: 11.1, 11.2, 11.3, 11.4, 11.5_

  - [x] 1.3 编写 `image_preprocessor` 属性测试
    - **Property 11: 手写痕迹去除不影响原图**
    - 验证 `remove_handwriting` 不修改原始输入数组，返回新数组
    - **验证: 需求 11.4**

  - [x] 1.4 实现 `ocr_service/ocr_handler.py` OCR 处理核心
    - 实现 `recognize_image(image_bytes, content_type)` 函数
    - 原图 Base64 编码为 Data URI 嵌入 `<img>` 标签（保留手写痕迹）
    - 调用 `remove_handwriting` 预处理后再进行 PaddleOCR 识别
    - 预处理失败时降级使用原图 OCR
    - 按 Y 坐标排序识别结果
    - 实现 `convert_math_to_latex(text)` 函数（中文符号替换、分数转换、MathJax 包裹）
    - 组装完整 HTML（原图 img div + OCR 文字 div）
    - _需求: 2.3, 2.4, 2.5, 2.6, 2.7, 2.8, 3.1, 3.2, 3.3, 3.4, 11.6, 11.7_

  - [x] 1.5 编写 `convert_math_to_latex` 属性测试
    - **Property 4: 中文数学符号 LaTeX 替换**
    - **Property 5: 分数表达式 LaTeX 转换**
    - **Property 6: 数学表达式 MathJax 包裹**
    - **验证: 需求 3.1, 3.2, 3.3**

  - [x] 1.6 编写 `recognize_image` 属性测试
    - **Property 3: OCR 识别结果按阅读顺序排序**
    - **Property 7: HTML 行包裹格式**
    - **Property 10: 原图始终保留**
    - **验证: 需求 2.5, 3.4, 2.3, 2.7, 2.8**

  - [x] 1.7 实现 `ocr_service/app.py` Flask 主应用
    - POST /ocr 接口：接收 multipart/form-data 图片，调用 `recognize_image`，返回 JSON
    - GET /health 健康检查接口
    - 端口通过环境变量 `OCR_SERVICE_PORT` 配置（默认 5000）
    - _需求: 10.1, 10.2, 10.3, 10.4_

- [x] 2. 检查点 - Python OCR 服务验证
  - 确保 Python OCR 服务可独立启动并通过 `/health` 和 `/ocr` 接口测试，如有问题请向用户确认。

- [x] 3. Go 后端：配置扩展与 OCR 客户端
  - [x] 3.1 修改 `config/config.go`，新增 OCR 服务配置
    - 新增 `OCRServiceURL` 字段（环境变量 `OCR_SERVICE_URL`，默认 `http://localhost:5000`）
    - 新增 `OCRTimeout` 字段（环境变量 `OCR_TIMEOUT`，默认 30）
    - _需求: 5.5_

  - [x] 3.2 新增 `model/subject_topic.go` 中的响应模型
    - 新增 `UploadResponse` 结构体（success, message, html）
    - 新增 `APIResponse` 结构体（success, message, data）
    - _需求: 4.5, 6.4_

  - [x] 3.3 新增 `handler/ocr_service.go`，实现 OCR 服务接口和 HTTP 客户端
    - 定义 `OCRService` 接口和 `OCRResult` 结构体
    - 实现 `httpOCRService`，通过 multipart/form-data 发送图片到 Python 服务
    - 设置 30 秒超时
    - 解析 JSON 响应
    - _需求: 2.1, 2.2, 5.1, 5.2, 5.5, 5.6_

- [x] 4. Go 后端：上传处理器与 JSON API
  - [x] 4.1 新增 `handler/upload_handler.go`，实现图片上传处理
    - 实现 `Upload` 方法：解析 multipart 表单、校验 MIME 类型和文件大小、调用 OCR 服务、构建 SubjectTopic 入库
    - 实现 `isValidImageType`、`respondJSON`、`parseIntOrDefault` 辅助函数
    - 错误处理：400（校验失败）、502（OCR 不可用）、500（数据库失败）
    - _需求: 1.1, 1.2, 1.3, 1.4, 1.5, 4.1, 4.2, 4.3, 4.4, 4.5, 4.6, 5.1, 5.2, 5.3, 5.4, 5.6, 6.4_

  - [x] 4.2 编写 `upload_handler.go` 属性测试
    - **Property 1: 图片 MIME 类型校验**
    - **Property 8: parseIntOrDefault 安全解析**
    - **验证: 需求 1.2, 4.2, 4.3**

  - [x] 4.3 编写 `upload_handler.go` 单元测试
    - 使用 mock OCRService 和 mock Repository 测试上传各分支
    - 测试校验失败、OCR 失败、数据库失败等场景
    - **Property 2: 失败请求的数据库不变量**
    - **Property 9: 数据完整性传递**
    - **验证: 需求 1.5, 4.6, 5.4**

  - [x] 4.4 扩展 `handler/subject_topic_handler.go`，新增 JSON API 方法
    - 实现 `ProblemsJSON` 方法：GET /api/problems，返回 JSON 格式题目列表，支持 several 和 right 筛选
    - 实现 `HandleProblem` 方法：路由分发 DELETE /api/problems/{id} 和 PUT /api/problems/{id}/right
    - 所有 API 响应设置 Content-Type: application/json; charset=utf-8
    - _需求: 6.1, 6.2, 6.3, 6.4_

  - [x] 4.5 编写 JSON API 单元测试
    - 测试 ProblemsJSON 筛选逻辑
    - 测试 HandleProblem 路由分发和参数解析
    - **Property 12: 正确状态更新幂等性**
    - **验证: 需求 6.1, 6.2, 6.3**

- [x] 5. 检查点 - Go 后端 API 验证
  - 确保所有 Go 代码编译通过，测试通过，如有问题请向用户确认。

- [x] 6. Go 后端：路由注册与静态文件服务
  - [x] 6.1 修改 `main.go`，注册新路由和服务
    - 初始化 OCRService 和 UploadHandler
    - 注册 /api/upload、/api/problems、/api/problems/ 路由
    - 配置 /static/ 静态文件服务
    - 根路径 / 重定向到 /static/upload.html
    - 保留原有 /problems 路由
    - _需求: 9.1, 9.2, 9.3_

- [x] 7. 前端页面实现
  - [x] 7.1 创建 `static/style.css` 公共样式
    - 上传区域、题目列表、按钮等基础样式
    - _需求: 7.1, 8.1_

  - [x] 7.2 创建 `static/upload.html` 图片上传页面
    - 图片上传区域（支持拖拽和点击选择）、图片预览
    - 年级选择下拉框
    - 前端校验：文件类型（JPG/PNG）和大小（10MB）
    - 上传成功后展示识别结果 HTML，触发 MathJax 渲染
    - 上传失败显示错误消息
    - 引入 MathJax 2.7.7 CDN
    - _需求: 7.1, 7.2, 7.3, 7.4, 7.5, 7.6, 7.7_

  - [x] 7.3 创建 `static/list.html` 题目列表页面
    - 默认加载未做对题目（right=0）
    - 筛选条件：年级、正确状态（未做对/已做对/全部）
    - 题目内容展示（原图 + OCR 文字），MathJax 渲染数学公式
    - "标记为已做对"/"标记为未做对" 按钮
    - 删除按钮
    - 引入 MathJax 2.7.7 CDN
    - _需求: 8.1, 8.2, 8.3, 8.4, 8.5, 8.6, 8.7_

  - [x] 7.4 编写前端交互测试
    - **Property 13: 默认显示未做对题目**
    - 验证页面加载时默认请求参数包含 r=0
    - **验证: 需求 8.3**

- [x] 8. 最终检查点 - 全链路验证
  - 确保所有代码编译通过、测试通过，Python OCR 服务和 Go 后端可正常协作，如有问题请向用户确认。

## 备注

- 标记 `*` 的子任务为可选测试任务，可跳过以加快 MVP 进度
- 每个任务引用了具体的需求编号，确保需求全覆盖
- 检查点任务用于阶段性验证，确保增量开发的正确性
- 属性测试验证设计文档中定义的正确性属性
- Go 端使用 `testing/quick` 进行属性测试，Python 端使用 `pytest` + `hypothesis`
