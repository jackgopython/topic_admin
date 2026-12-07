# 用户模块设计文档

## 概述

为 topic_admin 数学题目管理系统新增用户模块，提供用户注册、登录、JWT 身份认证和用户信息管理功能。设计遵循现有项目的 handler/repository/model 三层架构，使用 PostgreSQL 数据库存储用户数据，使用 bcrypt 进行密码哈希，使用 JWT 进行身份认证。

本模块新增以下核心组件：
- `model/user.go` — 用户数据模型
- `repository/user_repository.go` — 用户数据仓储
- `handler/user_handler.go` — 用户请求处理器
- `handler/auth_middleware.go` — JWT 认证中间件

## 架构

```mermaid
graph TD
    Client[客户端] -->|HTTP 请求| Router[路由层 main.go]
    Router -->|公开端点| UH[UserHandler]
    Router -->|受保护端点| AM[AuthMiddleware]
    AM -->|验证通过| UH
    AM -->|验证失败| E401[401 Unauthorized]
    UH -->|数据操作| UR[UserRepository]
    UH -->|密码处理| PH[PasswordHasher]
    UH -->|令牌生成/验证| JWT[JWT 工具]
    UR -->|SQL 查询| DB[(PostgreSQL topic.user)]
```

请求流程：
1. 公开端点（`/api/register`、`/api/login`）直接由 `UserHandler` 处理
2. 受保护端点（`/api/user/profile`、`/api/user/password`）先经过 `AuthMiddleware` 验证 JWT 令牌
3. `AuthMiddleware` 验证通过后将用户信息注入请求 `context.Context`，再交给 `UserHandler`
4. `UserHandler` 调用 `UserRepository` 进行数据库操作，调用 bcrypt 进行密码哈希/验证

## 组件与接口

### 1. UserHandler（用户请求处理器）

```go
// UserHandler 用户请求处理器
type UserHandler struct {
    userRepo repository.UserRepository
    jwtSecret []byte
}

// NewUserHandler 创建用户处理器实例
func NewUserHandler(userRepo repository.UserRepository, jwtSecret string) *UserHandler

// Register 处理用户注册 POST /api/register
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request)

// Login 处理用户登录 POST /api/login
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request)

// Profile 获取当前用户信息 GET /api/user/profile
func (h *UserHandler) Profile(w http.ResponseWriter, r *http.Request)

// ChangePassword 修改密码 PUT /api/user/password
func (h *UserHandler) ChangePassword(w http.ResponseWriter, r *http.Request)
```

### 2. AuthMiddleware（认证中间件）

```go
// AuthMiddleware 创建 JWT 认证中间件
func AuthMiddleware(jwtSecret []byte, next http.HandlerFunc) http.HandlerFunc
```

中间件从 `Authorization: Bearer <token>` 头部提取令牌，验证签名和过期时间，将用户 ID 和用户名注入 `context.Context`。

### 3. UserRepository（用户数据仓储接口）

```go
// UserRepository 用户仓储接口
type UserRepository interface {
    // CreateUser 创建新用户，返回创建后的用户（不含密码哈希）
    CreateUser(ctx context.Context, user *model.User) (*model.User, error)
    // FindByUsername 根据用户名查询用户（含密码哈希，用于登录验证）
    FindByUsername(ctx context.Context, username string) (*model.User, error)
    // FindByID 根据 ID 查询用户（不含密码哈希）
    FindByID(ctx context.Context, id int) (*model.User, error)
    // FindByEmail 根据邮箱查询用户
    FindByEmail(ctx context.Context, email string) (*model.User, error)
    // UpdatePassword 更新用户密码哈希
    UpdatePassword(ctx context.Context, id int, passwordHash string) error
}
```

### 4. JWT 工具函数

```go
// GenerateToken 生成 JWT 令牌
func GenerateToken(userID int, username string, secret []byte) (string, error)

// ParseToken 解析并验证 JWT 令牌
func ParseToken(tokenString string, secret []byte) (*Claims, error)
```

### 5. 密码哈希

直接使用 `golang.org/x/crypto/bcrypt` 包：
- `bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)` — 生成哈希
- `bcrypt.CompareHashAndPassword(hash, password)` — 验证密码

### 6. 输入验证函数

```go
// ValidateRegisterInput 验证注册请求参数
func ValidateRegisterInput(req *RegisterRequest) error

// ValidateEmail 验证邮箱格式
func ValidateEmail(email string) bool
```

## 数据模型

### User 模型

```go
// User 用户模型
type User struct {
    ID           int       `json:"id"`
    Username     string    `json:"username"`
    PasswordHash string    `json:"-"`          // JSON 序列化时排除
    Email        string    `json:"email"`
    CreatedAt    time.Time `json:"created_at"`
    UpdatedAt    time.Time `json:"updated_at"`
}
```

### JWT Claims

```go
// Claims JWT 令牌声明
type Claims struct {
    UserID   int    `json:"user_id"`
    Username string `json:"username"`
    jwt.RegisteredClaims
}
```

### 请求/响应结构体

```go
// RegisterRequest 注册请求
type RegisterRequest struct {
    Username string `json:"username"`
    Password string `json:"password"`
    Email    string `json:"email"`
}

// LoginRequest 登录请求
type LoginRequest struct {
    Username string `json:"username"`
    Password string `json:"password"`
}

// LoginResponse 登录响应
type LoginResponse struct {
    Token string `json:"token"`
}

// ChangePasswordRequest 修改密码请求
type ChangePasswordRequest struct {
    OldPassword string `json:"old_password"`
    NewPassword string `json:"new_password"`
}
```

### 数据库表结构

```sql
CREATE TABLE IF NOT EXISTS topic."user" (
    id SERIAL PRIMARY KEY,
    username VARCHAR(50) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    email VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_user_username ON topic."user"(username);
```

### 领域错误

```go
var (
    ErrUserNotFound      = fmt.Errorf("用户未找到")
    ErrDuplicateUsername = fmt.Errorf("用户名已存在")
    ErrDuplicateEmail    = fmt.Errorf("邮箱已存在")
)
```


## 正确性属性

*属性是在系统所有有效执行中都应成立的特征或行为——本质上是关于系统应该做什么的形式化陈述。属性是人类可读规范与机器可验证正确性保证之间的桥梁。*

### Property 1: 输入验证拒绝无效参数

*For any* 用户名长度 <3 或 >50 的字符串、密码长度 <6 的字符串、或不符合邮箱格式的字符串，`ValidateRegisterInput` 函数应返回非 nil 错误，且错误信息应明确指出具体的验证失败原因。

**Validates: Requirements 1.2, 1.3, 1.4, 5.3**

### Property 2: 密码哈希 round-trip

*For any* 有效密码字符串（长度 ≥6），使用 bcrypt 哈希后，`bcrypt.CompareHashAndPassword(hash, password)` 应返回 nil（验证通过）；对于任意不同的密码字符串，比较应返回非 nil 错误。

**Validates: Requirements 1.7**

### Property 3: User 序列化排除敏感字段

*For any* User 对象（包含任意 PasswordHash 值），其 JSON 序列化结果不应包含 `password_hash` 字段。

**Validates: Requirements 1.8, 4.2**

### Property 4: JWT 令牌 round-trip

*For any* 有效的 userID（正整数）和 username（非空字符串），`GenerateToken` 生成的令牌经 `ParseToken` 解析后，应返回相同的 userID 和 username，且过期时间应在当前时间之后约 24 小时。

**Validates: Requirements 2.4, 2.5**

### Property 5: 认证中间件正确注入用户上下文

*For any* 有效的 userID 和 username，使用正确 secret 生成的 JWT 令牌通过 `AuthMiddleware` 后，请求上下文中应包含相同的 userID 和 username。

**Validates: Requirements 3.1**

## 错误处理

### HTTP 错误响应

所有错误响应使用统一的 `model.APIResponse` 格式：

```json
{
  "success": false,
  "message": "具体错误描述"
}
```

### 错误码映射

| 场景 | HTTP 状态码 | 错误信息 |
|------|------------|---------|
| 参数校验失败 | 400 | 具体校验错误描述 |
| 认证失败（用户名/密码错误） | 401 | "用户名或密码错误" |
| 缺少/无效令牌 | 401 | "缺少认证令牌" / "无效的认证令牌" |
| 令牌过期 | 401 | "认证令牌已过期" |
| 用户名已存在 | 409 | "用户名已存在" |
| 邮箱已存在 | 409 | "邮箱已存在" |
| 请求方法不允许 | 405 | "不支持的请求方法" |
| 服务器内部错误 | 500 | "服务器内部错误" |

### 领域错误处理

Repository 层定义领域错误（`ErrUserNotFound`、`ErrDuplicateUsername`、`ErrDuplicateEmail`），Handler 层使用 `errors.Is` 判断并转换为对应的 HTTP 状态码。内部错误细节不暴露给客户端。

### 安全考虑

- 登录失败时统一返回"用户名或密码错误"，不区分用户名不存在和密码错误，防止用户名枚举攻击
- 密码哈希使用 bcrypt，不存储明文密码
- JWT secret 从环境变量 `JWT_SECRET` 读取，不硬编码

## 测试策略

### 属性测试（Property-Based Testing）

使用 `pgregory.net/rapid` 库进行属性测试，每个属性测试至少运行 100 次迭代。

每个测试用注释标注对应的设计属性：
- 格式：`// Feature: user-module, Property {number}: {property_text}`

属性测试覆盖：
- 输入验证逻辑（Property 1）
- 密码哈希 round-trip（Property 2）
- User 模型 JSON 序列化安全性（Property 3）
- JWT 令牌生成/解析 round-trip（Property 4）
- 认证中间件上下文注入（Property 5）

### 单元测试（Example-Based）

使用标准 `testing` 包，覆盖具体场景：
- 注册：用户名/邮箱重复（1.5, 1.6）
- 登录：成功、用户名不存在、密码错误（2.1, 2.2, 2.3）
- 令牌过期时间验证（2.6）
- 中间件：缺少头部、格式错误、过期令牌、签名错误（3.2, 3.3, 3.4, 3.5）
- Profile 端点返回正确字段（4.1）
- 修改密码：成功、旧密码错误（5.1, 5.2, 5.4）
- 路由方法限制（7.1-7.4）

### 依赖

新增 Go 依赖：
- `golang.org/x/crypto/bcrypt` — 密码哈希
- `github.com/golang-jwt/jwt/v5` — JWT 令牌
- `pgregory.net/rapid` — 属性测试
