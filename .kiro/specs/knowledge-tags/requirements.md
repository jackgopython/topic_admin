# 需求文档

## 简介

本文档定义了数学错题管理系统（`topic_admin`）新增"知识点标签"功能的需求。当前系统仅支持按年级（several）对题目进行分类，缺少知识点维度的标注能力。通过引入知识点标签（如"分数运算"、"几何面积"、"方程求解"等），用户可以为每道错题关联一个或多个知识点标签，从而更精准地定位孩子的薄弱环节，实现按知识点维度的筛选和统计分析。

## 术语表

- **Tag**：知识点标签实体，包含唯一标识和标签名称，存储在独立的数据库表中
- **Problem_Tag**：题目与标签的多对多关联关系，存储在关联表中
- **Tag_Repository**：标签数据库访问层，负责标签和关联关系的增删改查操作
- **Tag_Handler**：Go 后端的标签管理处理器，提供标签相关的 JSON API 接口
- **Upload_Page**：前端图片上传页面（`upload.html`），在确认入库时支持选择知识点标签
- **List_Page**：前端题目列表页面（`list.html`），支持按知识点标签筛选和显示标签信息
- **SubjectTopic**：题目数据模型，现有字段包括 exercise_problems、answer、several、right 等
- **Topic_Repository**：现有的题目数据库访问层

## 需求

### 需求 1：知识点标签数据模型与存储

**用户故事：** 作为系统管理员，我希望系统能持久化存储知识点标签及其与题目的关联关系，以便标签数据可靠地保存在数据库中。

#### 验收标准

1. THE Tag_Repository SHALL 在 PostgreSQL 数据库的 topic schema 下创建 `tag` 表，包含 `id`（自增主键）、`name`（标签名称，唯一且非空）、`created_at`（创建时间）字段
2. THE Tag_Repository SHALL 在 PostgreSQL 数据库的 topic schema 下创建 `problem_tag` 关联表，包含 `problem_id`（引用 subject_topic.id）、`tag_id`（引用 tag.id）字段，以 (problem_id, tag_id) 为联合主键
3. WHEN 删除一道题目时，THE Tag_Repository SHALL 通过外键级联删除 problem_tag 表中该题目的所有关联记录
4. WHEN 删除一个标签时，THE Tag_Repository SHALL 通过外键级联删除 problem_tag 表中该标签的所有关联记录
5. THE Tag 数据模型 SHALL 包含 `ID`（int）、`Name`（string）、`CreatedAt`（time.Time）字段，并支持 JSON 序列化

### 需求 2：标签管理 API

**用户故事：** 作为前端开发者，我希望后端提供标签管理的 JSON API，以便前端能够创建、查询和删除知识点标签。

#### 验收标准

1. WHEN 前端发送 GET /api/tags 请求时，THE Tag_Handler SHALL 返回 JSON 格式的所有标签列表，按名称排序
2. WHEN 前端发送 POST /api/tags 请求且请求体包含有效的 `name` 字段时，THE Tag_Handler SHALL 创建新标签并返回创建后的标签对象
3. WHEN 前端发送 POST /api/tags 请求且 `name` 字段为空或仅包含空白字符时，THE Tag_Handler SHALL 返回 HTTP 400 响应，JSON 消息为"标签名称不能为空"
4. WHEN 前端发送 POST /api/tags 请求且 `name` 与已有标签重复时，THE Tag_Handler SHALL 返回 HTTP 409 响应，JSON 消息为"标签已存在"
5. WHEN 前端发送 DELETE /api/tags/{id} 请求时，THE Tag_Handler SHALL 删除指定 ID 的标签并返回操作结果
6. THE Tag_Handler SHALL 对所有 API 响应设置 Content-Type 为 application/json; charset=utf-8

### 需求 3：题目与标签关联 API

**用户故事：** 作为前端开发者，我希望后端提供题目与标签关联管理的 API，以便前端能够为题目添加或移除知识点标签。

#### 验收标准

1. WHEN 前端发送 PUT /api/problems/{id}/tags 请求且请求体包含 `tag_ids` 数组时，THE Tag_Handler SHALL 替换该题目的所有标签关联为指定的标签集合
2. WHEN 前端发送 PUT /api/problems/{id}/tags 请求且 `tag_ids` 为空数组时，THE Tag_Handler SHALL 清除该题目的所有标签关联
3. WHEN 前端发送 GET /api/problems/{id}/tags 请求时，THE Tag_Handler SHALL 返回该题目关联的所有标签列表
4. WHEN `tag_ids` 数组中包含不存在的标签 ID 时，THE Tag_Handler SHALL 返回 HTTP 400 响应，JSON 消息为"包含无效的标签 ID"
5. WHEN 前端发送 GET /api/problems 请求且包含 `tag` 查询参数时，THE Tag_Handler SHALL 返回关联了指定标签 ID 的题目列表
6. WHEN 查询题目列表时，THE Tag_Handler SHALL 在每个题目对象中附带 `tags` 字段，包含该题目关联的所有标签信息

### 需求 4：确认入库时关联标签

**用户故事：** 作为用户，我希望在确认题目入库时能够选择知识点标签，以便题目从录入时就带有知识点分类信息。

#### 验收标准

1. WHEN 前端发送 POST /api/confirm 请求且请求体包含 `tag_ids` 数组时，THE Upload_Handler SHALL 在题目入库后将指定标签与该题目关联
2. WHEN 前端发送 POST /api/confirm 请求且未提供 `tag_ids` 字段或为空数组时，THE Upload_Handler SHALL 正常入库题目，不创建标签关联
3. WHEN 题目入库成功但标签关联失败时，THE Upload_Handler SHALL 返回 HTTP 200 响应，JSON 中包含 `success: true` 和警告消息"题目已入库，但标签关联失败"
4. THE Upload_Handler SHALL 确保题目入库和标签关联在同一数据库事务中执行，标签关联失败时题目仍保留

### 需求 5：上传页面标签选择

**用户故事：** 作为用户，我希望在上传页面确认入库时能够选择知识点标签，以便方便地为新题目分类。

#### 验收标准

1. WHEN 用户访问上传页面时，THE Upload_Page SHALL 在确认入库区域显示知识点标签选择组件，从 GET /api/tags 加载可用标签列表
2. WHEN 用户在标签选择组件中点击标签时，THE Upload_Page SHALL 切换该标签的选中状态，支持多选
3. WHEN 用户点击"确认入库"按钮时，THE Upload_Page SHALL 将选中的标签 ID 列表作为 `tag_ids` 字段包含在 POST /api/confirm 请求体中
4. WHEN 可用标签列表中没有合适的标签时，THE Upload_Page SHALL 提供"新建标签"输入框，用户输入标签名称后调用 POST /api/tags 创建新标签并自动选中
5. WHEN 新标签创建成功时，THE Upload_Page SHALL 将新标签添加到可用标签列表中并标记为选中状态

### 需求 6：列表页面标签筛选与显示

**用户故事：** 作为用户，我希望在题目列表页面能够按知识点标签筛选题目并查看每道题的标签，以便精准定位薄弱知识点进行复习。

#### 验收标准

1. WHEN 用户访问列表页面时，THE List_Page SHALL 在筛选栏中显示知识点标签下拉选择器，从 GET /api/tags 加载可用标签列表
2. WHEN 用户选择某个知识点标签进行筛选时，THE List_Page SHALL 在 GET /api/problems 请求中附加 `tag` 查询参数，仅显示关联了该标签的题目
3. WHEN 题目列表加载完成时，THE List_Page SHALL 在每道题目的元信息区域显示该题目关联的所有知识点标签，以徽章样式呈现
4. WHEN 用户点击题目上的某个标签徽章时，THE List_Page SHALL 自动将筛选条件切换为该标签并重新加载题目列表
5. WHEN 用户在列表页面查看题目时，THE List_Page SHALL 提供"编辑标签"按钮，点击后弹出标签选择组件，允许修改该题目的标签关联

### 需求 7：题目标签编辑

**用户故事：** 作为用户，我希望能够修改已入库题目的知识点标签，以便在复习过程中补充或调整标签分类。

#### 验收标准

1. WHEN 用户点击题目的"编辑标签"按钮时，THE List_Page SHALL 显示标签选择组件，预选该题目当前关联的标签
2. WHEN 用户修改标签选择并确认时，THE List_Page SHALL 发送 PUT /api/problems/{id}/tags 请求更新该题目的标签关联
3. WHEN 标签更新成功时，THE List_Page SHALL 刷新该题目的标签显示，无需重新加载整个列表
4. IF 标签更新请求失败，THEN THE List_Page SHALL 显示错误消息并恢复标签选择组件到修改前的状态

### 需求 8：知识点薄弱环节统计

**用户故事：** 作为家长，我希望能够查看按知识点维度的错题统计，以便直观了解孩子在哪些知识点上比较薄弱，有针对性地安排复习。

#### 验收标准

1. WHEN 前端发送 GET /api/tags/stats 请求时，THE Tag_Handler SHALL 返回 JSON 格式的知识点统计数据，包含每个标签关联的题目总数、未做对数量和已做对数量
2. WHEN 前端发送 GET /api/tags/stats 请求且包含 `s`（年级）查询参数时，THE Tag_Handler SHALL 仅统计指定年级的题目数据
3. THE Tag_Handler SHALL 按未做对数量降序排列统计结果，使薄弱知识点排在前面
4. WHEN 用户访问列表页面时，THE List_Page SHALL 在页面顶部显示"薄弱知识点"统计区域，从 GET /api/tags/stats 加载数据
5. THE List_Page SHALL 以进度条或数字方式展示每个知识点的掌握率（已做对数 / 总数），掌握率低的知识点以醒目颜色标注
6. WHEN 用户点击统计区域中的某个知识点时，THE List_Page SHALL 自动将筛选条件切换为该标签并重新加载题目列表

### 需求 9：标签相关路由注册

**用户故事：** 作为系统管理员，我希望标签相关的 API 路由被正确注册到 Go HTTP 服务器中，以便前端能够访问标签功能。

#### 验收标准

1. THE main 函数 SHALL 注册 GET /api/tags 路由到 Tag_Handler 的标签列表方法
2. THE main 函数 SHALL 注册 POST /api/tags 路由到 Tag_Handler 的创建标签方法
3. THE main 函数 SHALL 注册 DELETE /api/tags/{id} 路由到 Tag_Handler 的删除标签方法
4. THE main 函数 SHALL 注册 PUT /api/problems/{id}/tags 路由到 Tag_Handler 的更新题目标签方法
5. THE main 函数 SHALL 注册 GET /api/problems/{id}/tags 路由到 Tag_Handler 的查询题目标签方法
6. THE main 函数 SHALL 注册 GET /api/tags/stats 路由到 Tag_Handler 的知识点统计方法
