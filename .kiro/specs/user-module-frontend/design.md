# 技术设计文档：用户模块前端

## 概述

为 topic_admin 数学题目管理系统添加前端用户认证功能。基于已完成的后端 API（注册、登录、个人信息、修改密码），使用原生 HTML + CSS + JavaScript 实现以下前端功能：

- 统一的前端认证工具模块（auth.js）
- 登录页面（login.html）
- 注册页面（register.html）
- 个人信息与修改密码页面（profile.html）
- 导航栏改造：支持用户状态显示
- 受保护页面的认证守卫
- 表单无障碍与响应式适配

所有新页面复用现有 style.css 设计令牌（学术温暖主题），并在 style.css 中追加用户模块相关样式。

## 架构

### 整体架构

```mermaid
graph TD
    subgraph 浏览器
        A[auth.js<br/>认证工具模块] --> B[login.html]
        A --> C[register.html]
        A --> D[profile.html]
        A --> E[upload.html<br/>已有页面]
        A --> F[list.html<br/>已有页面]
    end

    subgraph 后端API
        G[POST /api/register]
        H[POST /api/login]
        I[GET /api/user/profile]
        J[PUT /api/user/password]
    end

    B -->|POST JSON| H
    C -->|POST JSON| G
    D -->|GET + Bearer Token| I
    D -->|PUT + Bearer Token| J
    A -->|JWT 存储/读取| K[localStorage]
```

### 认证流程

```mermaid
sequenceDiagram
    participant U as 用户
    participant P as 页面
    participant Auth as auth.js
    participant API as 后端API
    participant LS as localStorage

    Note over P: 页面加载
    P->>Auth: requireAuth()
    Auth->>LS: getToken()
    alt 无令牌
        Auth->>P: 重定向到 login.html
    else 有令牌
        Auth->>P: 继续渲染
    end

    Note over U: 登录流程
    U->>P: 提交用户名/密码
    P->>API: POST /api/login
    API-->>P: { success: true, data: { token } }
    P->>Auth: saveToken(token)
    Auth->>LS: 存储令牌
    P->>P: 跳转到 upload.html

    Note over U: 认证请求
    P->>Auth: authFetch(url, options)
    Auth->>LS: getToken()
    Auth->>API: 请求 + Authorization: Bearer token
    alt 401 响应
        Auth->>LS: removeToken()
        Auth->>P: 重定向到 login.html
    else 正常响应
        API-->>P: 返回数据
    end
```

### 文件结构

```
static/
├── auth.js          # 新增：认证工具模块
├── login.html       # 新增：登录页面
├── register.html    # 新增：注册页面
├── profile.html     # 新增：个人信息页面
├── upload.html      # 修改：集成导航栏用户状态 + 认证守卫
├── list.html        # 修改：集成导航栏用户状态 + 认证守卫
└── style.css        # 修改：追加用户模块样式
```

## 组件与接口

### 1. auth.js — 前端认证工具模块

所有页面通过 `<script src="auth.js"></script>` 引入，提供全局函数：

```javascript
// 令牌管理
function saveToken(token)    // 存储 JWT 到 localStorage
function getToken()          // 读取 JWT，无则返回 null
function removeToken()       // 清除 JWT

// 状态判断
function isLoggedIn()        // 返回 boolean，基于 localStorage 中是否存在令牌
function getUsername()       // 从 JWT payload 解析 username 字段（base64 解码）

// 认证请求
async function authFetch(url, options)
// 自动附加 Authorization: Bearer <token> 头部
// 收到 401 响应时：清除令牌 → 重定向到 login.html

// 登出
function logout()            // 清除令牌 → 重定向到 login.html

// 认证守卫
function requireAuth()       // 检查登录状态，未登录则重定向到 login.html
// 在受保护页面的 <script> 中同步调用，阻止页面内容渲染

// 导航栏渲染
function renderNav()         // 根据登录状态渲染导航栏右侧内容
```

**JWT payload 解析方式**：使用 `atob()` 解码 JWT 的第二段（payload），提取 `username` 字段。不做签名验证（签名验证由后端负责）。

### 2. 导航栏 HTML 结构

改造现有 `<nav class="nav">` 为 flex 布局，左侧链接 + 右侧用户状态：

```html
<nav class="nav" role="navigation" aria-label="主导航">
    <div class="nav-links">
        <a href="upload.html">上传题目</a>
        <a href="list.html">题目列表</a>
        <a href="profile.html">个人中心</a>
    </div>
    <div class="nav-user" id="navUser">
        <!-- 由 auth.js 的 renderNav() 动态填充 -->
    </div>
</nav>
```

- 已登录：右侧显示 `用户名` + `退出` 按钮
- 未登录：右侧显示 `登录` 链接

### 3. 页面表单结构

**登录页面**：
- 用户名输入框：`autocomplete="username"`
- 密码输入框：`type="password"`, `autocomplete="current-password"`
- 提交按钮 + 错误消息容器（`aria-live="polite"`）
- 注册链接

**注册页面**：
- 用户名输入框：`autocomplete="username"`
- 邮箱输入框：`type="email"`, `autocomplete="email"`
- 密码输入框：`type="password"`, `autocomplete="new-password"`
- 客户端验证：用户名 3-50 字符、密码 ≥6 字符、邮箱格式
- 提交按钮 + 错误消息容器（`aria-live="polite"`）+ 字段级错误
- 登录链接

**个人信息页面**：
- 信息展示区：用户名、邮箱、注册时间
- 修改密码表单：旧密码（`autocomplete="current-password"`）、新密码（`autocomplete="new-password"`）
- 提交按钮 + 错误/成功消息容器（`aria-live="polite"`）

### 4. API 交互接口

| 页面 | API | 方法 | 请求体 | 认证 |
|------|-----|------|--------|------|
| login.html | /api/login | POST | `{ username, password }` | 无 |
| register.html | /api/register | POST | `{ username, password, email }` | 无 |
| profile.html | /api/user/profile | GET | — | Bearer Token |
| profile.html | /api/user/password | PUT | `{ old_password, new_password }` | Bearer Token |

所有 API 响应格式：`{ success: boolean, message: string, data?: any }`

## 数据模型

### JWT 令牌结构（前端解析）

```javascript
// JWT payload（base64 解码后）
{
    "user_id": 1,
    "username": "zhangsan",
    "exp": 1700000000,  // 过期时间（Unix 时间戳）
    "iat": 1699913600   // 签发时间
}
```

### localStorage 存储

| Key | Value | 说明 |
|-----|-------|------|
| `token` | JWT 字符串 | 登录成功后存储，登出时清除 |

### API 响应数据结构

**登录响应** `POST /api/login`：
```json
{ "success": true, "message": "登录成功", "data": { "token": "eyJ..." } }
```

**注册响应** `POST /api/register`：
```json
{ "success": true, "message": "注册成功", "data": { "id": 1, "username": "zhangsan", "email": "z@example.com", "created_at": "..." } }
```

**个人信息响应** `GET /api/user/profile`：
```json
{ "success": true, "message": "ok", "data": { "id": 1, "username": "zhangsan", "email": "z@example.com", "created_at": "...", "updated_at": "..." } }
```

**修改密码响应** `PUT /api/user/password`：
```json
{ "success": true, "message": "密码修改成功" }
```

### 客户端验证规则

| 字段 | 规则 | 错误信息 |
|------|------|----------|
| 用户名 | 长度 3-50 字符 | "用户名长度必须在 3-50 个字符之间" |
| 密码 | 长度 ≥6 字符 | "密码长度不能少于 6 个字符" |
| 邮箱 | 符合邮箱格式正则 | "邮箱格式不正确" |
| 新密码 | 长度 ≥6 字符 | "新密码长度不能少于 6 个字符" |


## 正确性属性

*属性是在系统所有有效执行中都应成立的特征或行为——本质上是对系统应做什么的形式化陈述。属性是人类可读规范与机器可验证正确性保证之间的桥梁。*

### 属性 1：令牌存储往返一致性

*对任意*非空字符串 token，调用 saveToken(token) 后，getToken() 应返回该 token 且 isLoggedIn() 应返回 true；调用 removeToken() 后，getToken() 应返回 null 且 isLoggedIn() 应返回 false。

**验证需求：1.1, 1.2**

### 属性 2：JWT 用户名解析往返一致性

*对任意*仅包含 ASCII 可打印字符的用户名字符串，构造包含该用户名的 JWT 令牌（header.payload.signature 格式，payload 为 base64 编码的 JSON），调用 saveToken 后，getUsername() 应返回该用户名。

**验证需求：1.3**

### 属性 3：authFetch 自动附加认证头部

*对任意*已存储的令牌和任意请求 URL，authFetch 发出的请求头中应包含 `Authorization: Bearer <token>`，其中 token 与 getToken() 返回值一致。

**验证需求：1.4**

### 属性 4：表单提交请求体完整性

*对任意*有效的表单输入值组合：
- 登录表单提交的请求体应包含 `username` 和 `password` 字段，值与输入一致
- 注册表单提交的请求体应包含 `username`、`email` 和 `password` 字段，值与输入一致
- 修改密码表单提交的请求体应包含 `old_password` 和 `new_password` 字段，值与输入一致

**验证需求：2.3, 3.3, 5.4**

### 属性 5：API 错误信息透传显示

*对任意*非空错误消息字符串，当 API 返回 `{ success: false, message: <错误消息> }` 时，页面错误容器的文本内容应包含该错误消息。

**验证需求：2.5, 3.5, 5.6**

### 属性 6：客户端输入验证规则一致性

*对任意*字符串输入：
- 用户名验证：长度在 3-50 之间返回有效，否则返回无效
- 密码验证：长度 ≥6 返回有效，否则返回无效
- 邮箱验证：符合邮箱格式正则返回有效，否则返回无效

验证函数的判定结果应与上述规则严格一致。

**验证需求：3.7, 5.8**

### 属性 7：导航栏用户名渲染一致性

*对任意*包含用户名的有效 JWT 令牌，当令牌存在于 localStorage 时，renderNav() 生成的导航栏 HTML 应包含该用户名文本和退出按钮元素。

**验证需求：4.1**

## 错误处理

### 网络错误

- 所有 fetch 调用使用 try-catch 包裹
- 网络异常时显示通用错误信息："网络错误，请检查连接后重试"
- 错误信息通过 `aria-live="polite"` 容器显示，确保屏幕阅读器可播报

### API 错误响应

- 检查 `response.ok`，非 2xx 状态码时尝试解析 JSON 获取 `message` 字段
- 若 JSON 解析失败，显示 HTTP 状态码相关的通用错误信息
- 401 响应由 authFetch 统一处理：清除令牌 → 重定向到登录页

### 客户端验证错误

- 注册页面在提交前进行客户端验证
- 验证失败时在对应字段旁边内联显示错误信息（红色文本）
- 不阻止用户修改输入，用户修改后自动清除对应错误提示

### 令牌解析错误

- getUsername() 解析 JWT 失败时返回空字符串，不抛出异常
- 令牌格式异常不影响页面正常功能，仅导航栏不显示用户名

## 测试策略

### 属性测试（Property-Based Testing）

本功能包含纯函数逻辑（令牌管理、输入验证、JWT 解析），适合使用属性测试验证通用正确性。

- 测试库：[fast-check](https://github.com/dubzzz/fast-check)（JavaScript 属性测试库）
- 每个属性测试运行至少 100 次迭代
- 每个测试用注释标注对应的设计属性编号
- 标注格式：`Feature: user-module-frontend, Property {N}: {属性标题}`

测试文件：`static/auth.test.js`

覆盖的属性：
- 属性 1：令牌存储往返一致性
- 属性 2：JWT 用户名解析往返一致性
- 属性 3：authFetch 自动附加认证头部
- 属性 6：客户端输入验证规则一致性

### 单元测试（Example-Based Testing）

测试文件：`static/auth.test.js`（与属性测试同文件）

覆盖的场景：
- authFetch 收到 401 响应时清除令牌并重定向（需求 1.5）
- logout 函数清除令牌（需求 1.6）
- 已登录用户访问登录页自动跳转（需求 2.9）
- 注册成功后显示提示并跳转（需求 3.4）
- 认证守卫未登录时重定向（需求 6.1-6.4）
- 表单 label 与 input 关联正确（需求 7.1-7.3）
- 错误容器具有 aria-live="polite" 属性（需求 7.4-7.6）

### 不适用属性测试的需求

以下需求不适合属性测试，使用示例测试或手动验证：
- 视觉样式一致性（需求 8.1-8.3）：需要视觉回归测试
- 响应式布局（需求 8.4-8.6）：需要浏览器环境测试
- 导航栏布局一致性（需求 4.4, 8.7）：代码组织要求
- Enter 键提交（需求 7.7-7.9）：使用 `<form>` 元素原生支持
