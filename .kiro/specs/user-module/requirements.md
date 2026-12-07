# 需求文档

## 简介

为 topic_admin 数学题目管理系统增加用户模块，支持用户注册、登录、身份认证和基本的用户信息管理。用户模块将为后续的题目归属、学习进度追踪等功能提供基础。

## 术语表

- **User_Module**: 用户模块，负责用户注册、登录、认证和信息管理的子系统
- **User**: 系统中的注册用户实体，包含用户名、密码哈希、邮箱等属性
- **Auth_Token**: 认证令牌，用于标识已登录用户身份的 JWT 令牌
- **Password_Hasher**: 密码哈希组件，负责对用户密码进行安全哈希和验证
- **User_Repository**: 用户数据仓储，负责用户数据的持久化存取
- **User_Handler**: 用户请求处理器，负责处理用户相关的 HTTP 请求
- **Auth_Middleware**: 认证中间件，负责拦截请求并验证用户身份

## 需求

### 需求 1：用户注册

**用户故事：** 作为一个新用户，我希望能够注册账号，以便使用题目管理系统的功能。

#### 验收标准

1. WHEN 用户提交包含用户名、密码和邮箱的注册请求, THE User_Handler SHALL 验证请求参数并创建新用户账号
2. WHEN 用户提交的用户名长度少于 3 个字符或超过 50 个字符, THE User_Handler SHALL 返回 400 状态码和参数校验错误信息
3. WHEN 用户提交的密码长度少于 6 个字符, THE User_Handler SHALL 返回 400 状态码和密码长度不足的错误信息
4. WHEN 用户提交的邮箱格式不符合标准邮箱格式, THE User_Handler SHALL 返回 400 状态码和邮箱格式错误信息
5. WHEN 用户提交的用户名已被其他用户使用, THE User_Handler SHALL 返回 409 状态码和用户名已存在的错误信息
6. WHEN 用户提交的邮箱已被其他用户使用, THE User_Handler SHALL 返回 409 状态码和邮箱已存在的错误信息
7. THE Password_Hasher SHALL 使用 bcrypt 算法对用户密码进行哈希处理后再存储
8. WHEN 注册成功, THE User_Handler SHALL 返回 201 状态码和新创建的用户信息（不包含密码哈希）

### 需求 2：用户登录

**用户故事：** 作为一个已注册用户，我希望能够登录系统，以便访问需要认证的功能。

#### 验收标准

1. WHEN 用户提交包含用户名和密码的登录请求, THE User_Handler SHALL 验证凭据并返回认证令牌
2. WHEN 用户提交的用户名不存在, THE User_Handler SHALL 返回 401 状态码和认证失败的错误信息
3. WHEN 用户提交的密码与存储的密码哈希不匹配, THE User_Handler SHALL 返回 401 状态码和认证失败的错误信息
4. WHEN 登录成功, THE User_Handler SHALL 返回包含 JWT 格式 Auth_Token 的响应
5. THE Auth_Token SHALL 包含用户 ID、用户名和过期时间声明
6. THE Auth_Token SHALL 设置 24 小时的过期时间

### 需求 3：身份认证中间件

**用户故事：** 作为系统管理员，我希望受保护的 API 端点需要有效的认证令牌才能访问，以便保障系统安全。

#### 验收标准

1. WHEN 请求的 Authorization 头部包含有效的 Bearer 令牌, THE Auth_Middleware SHALL 将用户信息注入请求上下文并放行请求
2. WHEN 请求未携带 Authorization 头部, THE Auth_Middleware SHALL 返回 401 状态码和缺少认证令牌的错误信息
3. WHEN 请求携带的令牌格式不符合 Bearer 格式, THE Auth_Middleware SHALL 返回 401 状态码和令牌格式错误的信息
4. WHEN 请求携带的令牌已过期, THE Auth_Middleware SHALL 返回 401 状态码和令牌已过期的错误信息
5. WHEN 请求携带的令牌签名验证失败, THE Auth_Middleware SHALL 返回 401 状态码和无效令牌的错误信息

### 需求 4：获取当前用户信息

**用户故事：** 作为一个已登录用户，我希望能够查看自己的账号信息，以便确认个人资料。

#### 验收标准

1. WHEN 已认证用户发送获取个人信息的请求, THE User_Handler SHALL 返回该用户的用户名、邮箱和注册时间
2. THE User_Handler SHALL 在响应中排除密码哈希等敏感字段

### 需求 5：修改用户密码

**用户故事：** 作为一个已登录用户，我希望能够修改自己的密码，以便保障账号安全。

#### 验收标准

1. WHEN 已认证用户提交包含旧密码和新密码的修改请求, THE User_Handler SHALL 验证旧密码并更新为新密码
2. WHEN 用户提交的旧密码与当前密码不匹配, THE User_Handler SHALL 返回 400 状态码和旧密码错误的信息
3. WHEN 用户提交的新密码长度少于 6 个字符, THE User_Handler SHALL 返回 400 状态码和密码长度不足的错误信息
4. WHEN 密码修改成功, THE User_Handler SHALL 返回成功响应

### 需求 6：用户数据持久化

**用户故事：** 作为开发者，我希望用户数据能够安全可靠地存储在 PostgreSQL 数据库中，以便数据持久化。

#### 验收标准

1. THE User_Repository SHALL 在 topic schema 下创建 user 表，包含 id、username、password_hash、email、created_at 和 updated_at 字段
2. THE User_Repository SHALL 对 username 字段设置唯一约束
3. THE User_Repository SHALL 对 email 字段设置唯一约束
4. THE User_Repository SHALL 对 username 字段创建索引以加速查询
5. WHEN 查询指定用户名的用户记录不存在, THE User_Repository SHALL 返回明确的"用户未找到"领域错误
6. THE User_Repository SHALL 使用参数化查询防止 SQL 注入

### 需求 7：API 路由注册

**用户故事：** 作为开发者，我希望用户模块的 API 端点遵循现有项目的路由风格，以便保持一致性。

#### 验收标准

1. THE User_Module SHALL 在 `/api/register` 路径注册用户注册端点，仅接受 POST 方法
2. THE User_Module SHALL 在 `/api/login` 路径注册用户登录端点，仅接受 POST 方法
3. THE User_Module SHALL 在 `/api/user/profile` 路径注册获取用户信息端点，仅接受 GET 方法
4. THE User_Module SHALL 在 `/api/user/password` 路径注册修改密码端点，仅接受 PUT 方法
5. THE User_Module SHALL 对所有用户 API 端点返回 `application/json; charset=utf-8` 格式的响应
6. THE User_Module SHALL 使用与现有模块一致的 APIResponse 结构体作为统一响应格式
