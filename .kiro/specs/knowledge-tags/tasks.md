# 实现计划：知识点标签功能

## 概述

基于需求文档和设计文档，按照数据模型 → 数据库仓储 → 后端 API → 前端页面的顺序，逐步实现知识点标签功能。每个步骤在前一步基础上递增构建，确保无孤立代码。

## 任务

- [x] 1. 数据模型与数据库表结构
  - [x] 1.1 创建 `model/tag.go`，定义 Tag 和 TagStats 数据模型
    - 定义 `Tag` 结构体（ID, Name, CreatedAt），支持 JSON 序列化
    - 定义 `TagStats` 结构体（ID, Name, Total, Wrong, Correct），支持 JSON 序列化
    - _需求: 1.5_
  - [x] 1.2 扩展 `model/subject_topic.go`，为 SubjectTopic 添加 Tags 字段，为 QueryParams 添加 TagID 字段
    - SubjectTopic 增加 `Tags []Tag` 字段，JSON 标签为 `tags,omitempty`
    - QueryParams 增加 `TagID *int` 字段
    - _需求: 1.5, 3.6_
  - [x] 1.3 在 PostgreSQL 数据库中创建 `topic.tag` 表和 `topic.problem_tag` 关联表
    - 创建 `topic.tag` 表：id SERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL UNIQUE, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
    - 创建 `topic.problem_tag` 表：problem_id 引用 subject_topic(id) ON DELETE CASCADE, tag_id 引用 tag(id) ON DELETE CASCADE, 联合主键 (problem_id, tag_id)
    - 创建索引 idx_problem_tag_tag_id 和 idx_problem_tag_problem_id
    - _需求: 1.1, 1.2, 1.3, 1.4_
  - [x] 1.4 编写 Tag JSON 序列化 round-trip 属性测试
    - **Property 1: Tag JSON 序列化 round-trip**
    - 在 `model/tag_test.go` 中，生成随机 Tag 对象，验证 JSON 序列化后反序列化得到等价对象
    - **验证: 需求 1.5**

- [x] 2. 标签仓储层实现
  - [x] 2.1 创建 `repository/tag_repository.go`，定义 TagRepository 接口并实现
    - 实现 FindAllTags：查询所有标签，按名称排序
    - 实现 CreateTag：创建新标签，处理唯一约束冲突（PostgreSQL 错误码 23505）
    - 实现 DeleteTag：删除指定 ID 的标签
    - 实现 GetProblemTags：获取指定题目关联的所有标签
    - 实现 SetProblemTags（事务版本）：先删后插，替换题目的所有标签关联
    - 实现 SetProblemTagsNonTx：非事务版本，用于列表页编辑标签
    - 实现 ValidateTagIDs：验证标签 ID 列表是否全部存在
    - 实现 GetTagStats：获取知识点统计数据，支持按年级筛选，按 wrong 降序排列
    - 实现 GetProblemTagsBatch：批量获取多个题目的标签
    - _需求: 1.1, 1.2, 1.3, 1.4, 2.1, 2.2, 2.5, 3.1, 3.2, 3.3, 3.4, 3.5, 8.1, 8.2, 8.3_
  - [x] 2.2 扩展 `repository/subject_topic_repository.go`，添加 InsertWithTx 和 BeginTx 方法
    - InsertWithTx：在事务中插入题目并返回新 ID（使用 RETURNING id）
    - BeginTx：开启数据库事务
    - 在 SubjectTopicRepository 接口中添加这两个方法声明
    - _需求: 4.1, 4.4_

- [x] 3. 检查点 - 确保仓储层编译通过
  - 确保所有代码编译通过，ask the user if questions arise.

- [x] 4. 标签管理 API 处理器
  - [x] 4.1 创建 `handler/tag_handler.go`，实现 TagHandler 处理器
    - 实现 HandleTags：路由分发 GET（列表）和 POST（创建），设置 Content-Type 为 application/json; charset=utf-8
    - 实现 HandleTagDelete：处理 DELETE /api/tags/{id}，解析路径中的 ID
    - 实现 HandleProblemTags：路由分发 GET（查询题目标签）和 PUT（更新题目标签）
    - 实现 HandleTagStats：处理 GET /api/tags/stats，支持 `s` 查询参数按年级筛选
    - 创建标签时验证名称非空、处理重复名称返回 409
    - 更新题目标签时验证 tag_ids 有效性，无效返回 400
    - _需求: 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 3.1, 3.2, 3.3, 3.4, 8.1, 8.2, 8.3_
  - [x] 4.2 编写空白标签名称被拒绝的属性测试
    - **Property 2: 空白标签名称被拒绝**
    - 在 `handler/tag_handler_test.go` 中，生成随机空白字符串，验证创建请求返回 400
    - **验证: 需求 2.3**
  - [x] 4.3 编写重复标签名称被拒绝的属性测试
    - **Property 3: 重复标签名称被拒绝**
    - 在 `handler/tag_handler_test.go` 中，生成随机有效名称，连续创建两次，验证第二次返回 409
    - **验证: 需求 2.4**

- [x] 5. 确认入库支持标签关联
  - [x] 5.1 修改 `handler/upload_handler.go`，Confirm 方法支持 tag_ids 参数
    - 扩展 confirmRequest 结构体，添加 TagIDs []int 字段
    - Confirm 方法中使用事务：先 InsertWithTx 插入题目，再 SetProblemTags 关联标签
    - tag_ids 为空或未提供时正常入库不创建关联
    - 标签关联失败时题目仍保留，返回 success: true 和警告消息
    - UploadHandler 结构体需注入 TagRepository 依赖
    - _需求: 4.1, 4.2, 4.3, 4.4_
  - [x] 5.2 编写 Confirm 带 tag_ids 入库流程的单元测试
    - 在 `handler/upload_handler_test.go` 中测试正常关联、空 tag_ids、关联失败但题目保留等场景
    - _需求: 4.1, 4.2, 4.3, 4.4_

- [x] 6. 题目列表 API 支持标签
  - [x] 6.1 修改 `handler/subject_topic_handler.go`，ProblemsJSON 支持 tag 筛选和返回标签信息
    - 解析 `tag` 查询参数，传入 QueryParams.TagID
    - 查询题目后批量获取标签（GetProblemTagsBatch），附加到每个题目的 Tags 字段
    - SubjectTopicHandler 需注入 TagRepository 依赖
    - _需求: 3.5, 3.6_
  - [x] 6.2 修改 `repository/subject_topic_repository.go`，FindAll 支持按 TagID 筛选
    - 当 QueryParams.TagID 不为 nil 时，JOIN problem_tag 表筛选
    - _需求: 3.5_

- [x] 7. 路由注册
  - [x] 7.1 修改 `main.go`，注册标签相关路由并注入依赖
    - 创建 TagRepository 和 TagHandler 实例
    - 注册 GET/POST /api/tags → HandleTags
    - 注册 DELETE /api/tags/ → HandleTagDelete（路径前缀匹配）
    - 注册 GET /api/tags/stats → HandleTagStats
    - 注册 GET/PUT /api/problems/{id}/tags → HandleProblemTags（通过现有 HandleProblem 路由扩展或新增路由）
    - 将 TagRepository 注入 UploadHandler 和 SubjectTopicHandler
    - _需求: 9.1, 9.2, 9.3, 9.4, 9.5, 9.6_

- [x] 8. 检查点 - 确保后端编译通过并可运行
  - 确保所有代码编译通过，ask the user if questions arise.

- [x] 9. 上传页面标签选择
  - [x] 9.1 修改 `static/upload.html`，在确认入库区域添加标签选择组件
    - 页面加载时从 GET /api/tags 获取可用标签列表
    - 在确认入库区域（图片识别模式和手动输入模式）显示标签选择组件，支持多选切换
    - 提供"新建标签"输入框，调用 POST /api/tags 创建新标签并自动选中
    - 确认入库时将选中的 tag_ids 包含在 POST /api/confirm 请求体中
    - _需求: 5.1, 5.2, 5.3, 5.4, 5.5_

- [x] 10. 列表页面标签筛选与显示
  - [x] 10.1 修改 `static/list.html`，添加标签筛选、标签显示和薄弱知识点统计
    - 筛选栏添加知识点标签下拉选择器，从 GET /api/tags 加载
    - 选择标签筛选时在 GET /api/problems 请求中附加 `tag` 参数
    - 每道题目的元信息区域显示关联的标签徽章
    - 点击标签徽章自动切换筛选条件并重新加载
    - _需求: 6.1, 6.2, 6.3, 6.4_
  - [x] 10.2 修改 `static/list.html`，添加题目标签编辑功能
    - 每道题目添加"编辑标签"按钮
    - 点击后弹出标签选择组件，预选当前标签
    - 确认修改后发送 PUT /api/problems/{id}/tags 更新
    - 更新成功后刷新该题目的标签显示，失败时恢复原状态
    - _需求: 6.5, 7.1, 7.2, 7.3, 7.4_
  - [x] 10.3 修改 `static/list.html`，添加薄弱知识点统计区域
    - 页面顶部显示"薄弱知识点"统计区域，从 GET /api/tags/stats 加载
    - 以进度条展示每个知识点的掌握率，掌握率低的以醒目颜色标注
    - 点击统计区域中的知识点自动切换筛选条件
    - _需求: 8.4, 8.5, 8.6_

- [x] 11. 最终检查点 - 确保所有功能完整
  - 确保所有代码编译通过，前端页面功能正常，ask the user if questions arise.

## 备注

- 标记 `*` 的任务为可选任务，可跳过以加快 MVP 进度
- 每个任务引用了具体的需求编号，确保可追溯性
- 检查点任务用于阶段性验证，确保增量构建的正确性
- 属性测试验证设计文档中定义的正确性属性
- 单元测试验证具体场景和边界条件
