# 需求文档

## 简介

为 topic_admin 数学题目管理系统的已有用户模块（后端 API 已完成）添加前端页面。包括用户注册/登录页面、个人信息页面、修改密码功能，以及在现有页面中集成用户认证状态显示和受保护页面的认证检查。前端使用原生 HTML + CSS + JavaScript，与现有页面风格（学术温暖主题）保持一致。

## 术语表

- **Frontend_Auth**: 前端认证模块，负责管理 JWT 令牌的存储、读取、清除以及认证状态判断
- **Nav_Bar**: 导航栏组件，页面顶部的导航区域，包含页面链接和用户状态显示
- **Login_Page**: 登录页面，提供用户名和密码输入表单，调用 POST /api/login 接口
- **Register_Page**: 注册页面，提供用户名、密码、邮箱输入表单，调用 POST /api/register 接口
- **Profile_Page**: 个人信息页面，展示当前登录用户的信息并提供修改密码功能
- **Auth_Guard**: 认证守卫，在受保护页面加载时检查用户登录状态，未登录时重定向到登录页面
- **Token_Storage**: 令牌存储，使用 localStorage 存储和管理 JWT 令牌

## 需求

### 需求 1：前端认证工具模块

**用户故事：** 作为开发者，我希望有一个统一的前端认证工具模块，以便在所有页面中复用令牌管理和认证状态逻辑。

#### 验收标准

1. THE Frontend_Auth SHALL 提供 saveToken、getToken、removeToken 函数，使用 localStorage 存储 JWT 令牌
2. THE Frontend_Auth SHALL 提供 isLoggedIn 函数，根据 Token_Storage 中是否存在有效令牌返回布尔值
3. THE Frontend_Auth SHALL 提供 getUsername 函数，从存储的令牌中解析并返回当前用户名
4. THE Frontend_Auth SHALL 提供 authFetch 函数，自动在请求头中附加 Authorization: Bearer 令牌
5. WHEN authFetch 收到 401 响应, THE Frontend_Auth SHALL 清除本地令牌并重定向用户到 Login_Page
6. THE Frontend_Auth SHALL 提供 logout 函数，清除令牌并重定向到 Login_Page
7. THE Frontend_Auth SHALL 作为独立的 JavaScript 文件（auth.js），可被所有页面通过 script 标签引入

### 需求 2：登录页面

**用户故事：** 作为已注册用户，我希望能够通过登录页面输入凭据登录系统，以便访问需要认证的功能。

#### 验收标准

1. THE Login_Page SHALL 提供用户名和密码两个输入字段，每个字段配有对应的 label 元素
2. THE Login_Page SHALL 对用户名输入框设置 autocomplete="username"，对密码输入框设置 autocomplete="current-password" 和 type="password"
3. WHEN 用户提交登录表单, THE Login_Page SHALL 向 POST /api/login 发送包含用户名和密码的 JSON 请求
4. WHEN 登录接口返回 success 为 true, THE Login_Page SHALL 将返回的令牌存储到 Token_Storage 并跳转到上传题目页面
5. WHEN 登录接口返回 success 为 false, THE Login_Page SHALL 在表单下方内联显示接口返回的错误信息
6. WHILE 登录请求正在进行, THE Login_Page SHALL 禁用提交按钮并显示"登录中…"文本
7. THE Login_Page SHALL 提供指向 Register_Page 的链接，文本为"还没有账号？立即注册"
8. THE Login_Page SHALL 使用与现有页面一致的学术温暖主题样式
9. WHEN 用户已处于登录状态访问 Login_Page, THE Login_Page SHALL 自动跳转到上传题目页面

### 需求 3：注册页面

**用户故事：** 作为新用户，我希望能够通过注册页面创建账号，以便开始使用题目管理系统。

#### 验收标准

1. THE Register_Page SHALL 提供用户名、邮箱和密码三个输入字段，每个字段配有对应的 label 元素
2. THE Register_Page SHALL 对用户名输入框设置 autocomplete="username"，对邮箱输入框设置 type="email" 和 autocomplete="email"，对密码输入框设置 type="password" 和 autocomplete="new-password"
3. WHEN 用户提交注册表单, THE Register_Page SHALL 向 POST /api/register 发送包含用户名、邮箱和密码的 JSON 请求
4. WHEN 注册接口返回 success 为 true, THE Register_Page SHALL 显示注册成功提示并在 2 秒后自动跳转到 Login_Page
5. WHEN 注册接口返回 success 为 false, THE Register_Page SHALL 在表单下方内联显示接口返回的错误信息
6. WHILE 注册请求正在进行, THE Register_Page SHALL 禁用提交按钮并显示"注册中…"文本
7. THE Register_Page SHALL 在提交前进行客户端验证：用户名长度 3-50 个字符、密码长度至少 6 个字符、邮箱格式合法
8. WHEN 客户端验证失败, THE Register_Page SHALL 在对应字段旁边内联显示具体的验证错误信息
9. THE Register_Page SHALL 提供指向 Login_Page 的链接，文本为"已有账号？立即登录"
10. THE Register_Page SHALL 使用与现有页面一致的学术温暖主题样式

### 需求 4：导航栏用户状态集成

**用户故事：** 作为用户，我希望在导航栏中看到自己的登录状态，以便快速了解当前身份并进行登录/登出操作。

#### 验收标准

1. WHEN 用户已登录, THE Nav_Bar SHALL 在导航栏右侧显示当前用户名和"退出"按钮
2. WHEN 用户未登录, THE Nav_Bar SHALL 在导航栏右侧显示"登录"链接
3. WHEN 用户点击"退出"按钮, THE Nav_Bar SHALL 调用 Frontend_Auth 的 logout 函数清除令牌并跳转到 Login_Page
4. THE Nav_Bar SHALL 在所有现有页面（upload.html、list.html）和新增页面中保持一致的用户状态显示
5. THE Nav_Bar SHALL 在导航链接中新增"个人中心"链接，指向 Profile_Page

### 需求 5：个人信息与修改密码页面

**用户故事：** 作为已登录用户，我希望能够查看个人信息并修改密码，以便管理自己的账号。

#### 验收标准

1. WHEN Profile_Page 加载时, THE Profile_Page SHALL 调用 GET /api/user/profile 获取并展示当前用户的用户名、邮箱和注册时间
2. THE Profile_Page SHALL 提供修改密码表单，包含旧密码和新密码两个输入字段，每个字段配有对应的 label 元素
3. THE Profile_Page SHALL 对旧密码输入框设置 autocomplete="current-password"，对新密码输入框设置 autocomplete="new-password"
4. WHEN 用户提交修改密码表单, THE Profile_Page SHALL 向 PUT /api/user/password 发送包含旧密码和新密码的 JSON 请求，请求头附带 JWT 令牌
5. WHEN 修改密码接口返回 success 为 true, THE Profile_Page SHALL 显示成功提示并清空密码输入框
6. WHEN 修改密码接口返回 success 为 false, THE Profile_Page SHALL 在表单下方内联显示接口返回的错误信息
7. WHILE 修改密码请求正在进行, THE Profile_Page SHALL 禁用提交按钮并显示"修改中…"文本
8. THE Profile_Page SHALL 在提交前验证新密码长度至少 6 个字符
9. IF 用户未登录访问 Profile_Page, THEN THE Auth_Guard SHALL 重定向用户到 Login_Page

### 需求 6：受保护页面认证检查

**用户故事：** 作为系统管理员，我希望上传题目和题目列表等页面需要登录后才能访问，以便保障系统安全。

#### 验收标准

1. WHEN upload.html 页面加载时, THE Auth_Guard SHALL 检查用户登录状态，未登录时重定向到 Login_Page
2. WHEN list.html 页面加载时, THE Auth_Guard SHALL 检查用户登录状态，未登录时重定向到 Login_Page
3. WHEN profile.html 页面加载时, THE Auth_Guard SHALL 检查用户登录状态，未登录时重定向到 Login_Page
4. THE Auth_Guard SHALL 在页面内容渲染前完成认证检查，避免未认证用户看到页面内容闪烁

### 需求 7：表单无障碍与交互规范

**用户故事：** 作为使用辅助技术的用户，我希望所有表单都符合无障碍规范，以便顺畅地完成注册、登录和密码修改操作。

#### 验收标准

1. THE Login_Page SHALL 为所有表单输入框提供关联的 label 元素，使用 for 属性与输入框 id 对应
2. THE Register_Page SHALL 为所有表单输入框提供关联的 label 元素，使用 for 属性与输入框 id 对应
3. THE Profile_Page SHALL 为所有表单输入框提供关联的 label 元素，使用 for 属性与输入框 id 对应
4. WHEN 表单提交后出现错误信息, THE Login_Page SHALL 使用 aria-live="polite" 属性的容器显示错误，使屏幕阅读器能够播报
5. WHEN 表单提交后出现错误信息, THE Register_Page SHALL 使用 aria-live="polite" 属性的容器显示错误，使屏幕阅读器能够播报
6. WHEN 表单提交后出现错误信息, THE Profile_Page SHALL 使用 aria-live="polite" 属性的容器显示错误，使屏幕阅读器能够播报
7. THE Login_Page SHALL 支持按 Enter 键提交表单
8. THE Register_Page SHALL 支持按 Enter 键提交表单
9. THE Profile_Page SHALL 支持按 Enter 键提交修改密码表单

### 需求 8：样式一致性与响应式

**用户故事：** 作为用户，我希望新增的页面与现有页面风格一致，并在移动设备上也能正常使用。

#### 验收标准

1. THE Login_Page SHALL 复用现有 style.css 中定义的设计令牌（颜色、圆角、字体、阴影变量）
2. THE Register_Page SHALL 复用现有 style.css 中定义的设计令牌
3. THE Profile_Page SHALL 复用现有 style.css 中定义的设计令牌
4. WHEN 视口宽度小于 600px, THE Login_Page SHALL 将表单宽度调整为全宽并保持可用性
5. WHEN 视口宽度小于 600px, THE Register_Page SHALL 将表单宽度调整为全宽并保持可用性
6. WHEN 视口宽度小于 600px, THE Profile_Page SHALL 将表单宽度调整为全宽并保持可用性
7. THE Nav_Bar SHALL 在所有页面中使用一致的布局，导航链接在左侧，用户状态在右侧
