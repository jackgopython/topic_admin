# 任务列表

## 1. 数据模型与数据库初始化
- [x] 1.1 创建 `model/user.go`，定义 User、Claims、RegisterRequest、LoginRequest、ChangePasswordRequest、LoginResponse 结构体和领域错误
- [x] 1.2 在 `config/config.go` 中添加 `JWTSecret` 配置项（从环境变量 `JWT_SECRET` 读取）
- [x] 1.3 在 `config/config.go` 的 `InitDB` 函数中添加 user 表和索引的初始化 SQL

## 2. 用户数据仓储
- [x] 2.1 创建 `repository/user_repository.go`，定义 UserRepository 接口和 userRepository 实现
- [x] 2.2 实现 CreateUser 方法（INSERT，处理唯一约束冲突返回领域错误）
- [x] 2.3 实现 FindByUsername 方法（含密码哈希，处理 sql.ErrNoRows 返回 ErrUserNotFound）
- [x] 2.4 实现 FindByID 方法（不含密码哈希）
- [x] 2.5 实现 FindByEmail 方法
- [x] 2.6 实现 UpdatePassword 方法

## 3. 输入验证与工具函数
- [x] 3.1 在 `handler/user_handler.go` 中实现 ValidateRegisterInput 函数（用户名长度 3-50、密码长度 ≥6、邮箱格式校验）
- [x] 3.2 在 `handler/user_handler.go` 中实现 ValidateEmail 函数
- [x] 3.3 在 `handler/user_handler.go` 中实现 GenerateToken 和 ParseToken JWT 工具函数

## 4. 用户请求处理器
- [x] 4.1 创建 `handler/user_handler.go`，定义 UserHandler 结构体和 NewUserHandler 构造函数
- [x] 4.2 实现 Register 方法（参数验证、密码哈希、创建用户、返回 201）
- [x] 4.3 实现 Login 方法（查找用户、验证密码、生成 JWT、返回令牌）
- [x] 4.4 实现 Profile 方法（从 context 获取用户 ID、查询用户信息、返回不含密码的响应）
- [x] 4.5 实现 ChangePassword 方法（验证旧密码、校验新密码长度、更新密码哈希）
- [x] 4.6 为 Register 和 Login 添加 HTTP 方法检查（仅 POST）
- [x] 4.7 为 Profile 添加 HTTP 方法检查（仅 GET），为 ChangePassword 添加 HTTP 方法检查（仅 PUT）

## 5. 认证中间件
- [x] 5.1 创建 `handler/auth_middleware.go`，实现 AuthMiddleware 函数
- [x] 5.2 实现 Authorization 头部解析（Bearer 格式校验）
- [x] 5.3 实现令牌验证（签名、过期时间）并将用户信息注入 context

## 6. 路由注册
- [x] 6.1 在 `main.go` 中初始化 UserHandler，注册 `/api/register` 和 `/api/login` 路由
- [x] 6.2 在 `main.go` 中注册受保护路由 `/api/user/profile` 和 `/api/user/password`（包裹 AuthMiddleware）
- [x] 6.3 在 `config/config.go` 的 LoadConfig 中添加 JWTSecret 环境变量读取

## 7. 属性测试
- [x] 7.1 创建 `handler/user_handler_property_test.go`，添加 `go get pgregory.net/rapid` 依赖
- [x] 7.2 实现 Property 1: 输入验证拒绝无效参数（生成无效用户名/密码/邮箱，验证 ValidateRegisterInput 返回错误）
- [x] 7.3 实现 Property 2: 密码哈希 round-trip（生成随机密码，bcrypt 哈希后验证匹配）
- [x] 7.4 实现 Property 3: User 序列化排除敏感字段（生成随机 User，JSON 序列化不含 password_hash）
- [x] 7.5 实现 Property 4: JWT 令牌 round-trip（生成随机 userID/username，GenerateToken 后 ParseToken 验证一致）
- [x] 7.6 实现 Property 5: 认证中间件正确注入用户上下文

## 8. 单元测试
- [x] 8.1 创建 `handler/user_handler_test.go`，编写注册端点单元测试（成功、用户名重复、邮箱重复）
- [x] 8.2 编写登录端点单元测试（成功、用户名不存在、密码错误）
- [x] 8.3 编写认证中间件单元测试（缺少头部、格式错误、过期令牌、签名错误）
- [x] 8.4 编写 Profile 和 ChangePassword 端点单元测试
