# 实现计划：用户模块前端

## 概述

基于已完成的后端用户 API，使用原生 HTML + CSS + JavaScript 实现前端用户认证功能。包括认证工具模块、登录/注册/个人信息页面、导航栏改造、认证守卫，以及在现有页面中集成用户状态。所有新页面复用现有学术温暖主题样式。

## 任务

- [x] 1. 实现前端认证工具模块 auth.js
  - [x] 1.1 创建 static/auth.js，实现令牌管理函数（saveToken、getToken、removeToken、isLoggedIn）
    - 使用 localStorage 存储 JWT 令牌，key 为 `token`
    - isLoggedIn 根据 localStorage 中是否存在令牌返回布尔值
    - _需求：1.1, 1.2_

  - [x] 1.2 实现 getUsername 函数，从 JWT payload 中解析用户名
    - 使用 atob() 解码 JWT 第二段（payload），提取 username 字段
    - 解析失败时返回空字符串，不抛出异常
    - _需求：1.3_

  - [x] 1.3 实现 authFetch 函数，自动附加 Authorization 头部
    - 自动在请求头中附加 `Authorization: Bearer <token>`
    - 收到 401 响应时清除令牌并重定向到 login.html
    - 所有 fetch 调用使用 try-catch 包裹，网络异常时显示通用错误信息
    - _需求：1.4, 1.5_

  - [x] 1.4 实现 logout 和 requireAuth 函数
    - logout：清除令牌并重定向到 login.html
    - requireAuth：检查登录状态，未登录则重定向到 login.html，在页面 script 中同步调用
    - _需求：1.6, 1.7_

  - [x] 1.5 实现 renderNav 函数，根据登录状态渲染导航栏右侧内容
    - 已登录：显示用户名 + 退出按钮
    - 未登录：显示登录链接
    - _需求：4.1, 4.2, 4.3_

  - [x] 1.6 实现客户端验证函数（validateUsername、validatePassword、validateEmail）
    - 用户名：长度 3-50 字符
    - 密码：长度 ≥6 字符
    - 邮箱：符合邮箱格式正则
    - 导出为全局函数供页面调用
    - _需求：3.7, 5.8_

  - [x] 1.7 编写属性测试：令牌存储往返一致性
    - **属性 1：令牌存储往返一致性**
    - **验证需求：1.1, 1.2**
    - 在 static/auth.test.js 中使用 fast-check 实现
    - 对任意非空字符串 token，saveToken 后 getToken 返回该 token 且 isLoggedIn 返回 true；removeToken 后 getToken 返回 null 且 isLoggedIn 返回 false

  - [x] 1.8 编写属性测试：JWT 用户名解析往返一致性
    - **属性 2：JWT 用户名解析往返一致性**
    - **验证需求：1.3**
    - 对任意 ASCII 可打印字符用户名，构造 JWT 令牌后 getUsername 应返回该用户名

  - [x] 1.9 编写属性测试：authFetch 自动附加认证头部
    - **属性 3：authFetch 自动附加认证头部**
    - **验证需求：1.4**
    - 对任意已存储令牌和请求 URL，authFetch 发出的请求头应包含正确的 Authorization 头

  - [x] 1.10 编写属性测试：客户端输入验证规则一致性
    - **属性 6：客户端输入验证规则一致性**
    - **验证需求：3.7, 5.8**
    - 对任意字符串，验证函数的判定结果应与规则严格一致

  - [x] 1.11 编写单元测试：authFetch 401 处理、logout、requireAuth
    - 测试 authFetch 收到 401 响应时清除令牌并重定向
    - 测试 logout 清除令牌
    - 测试 requireAuth 未登录时重定向
    - _需求：1.5, 1.6, 6.1-6.4_

- [x] 2. 检查点 - 确认 auth.js 模块完成
  - 确保所有测试通过，如有问题请向用户确认。

- [x] 3. 实现登录页面 login.html
  - [x] 3.1 创建 static/login.html，包含登录表单和导航栏
    - 用户名输入框：autocomplete="username"，配有 label（for 属性关联）
    - 密码输入框：type="password"，autocomplete="current-password"，配有 label
    - 使用 `<form>` 元素包裹，原生支持 Enter 键提交
    - 错误消息容器使用 aria-live="polite"
    - 引入 auth.js，调用 renderNav() 渲染导航栏
    - 提供指向 register.html 的链接："还没有账号？立即注册"
    - _需求：2.1, 2.2, 2.7, 2.8, 7.1, 7.4, 7.7_

  - [x] 3.2 实现登录表单提交逻辑
    - 向 POST /api/login 发送 JSON 请求 { username, password }
    - 成功时调用 saveToken 存储令牌并跳转到 upload.html
    - 失败时内联显示 API 返回的错误信息
    - 请求中禁用按钮并显示"登录中…"
    - 已登录用户访问时自动跳转到 upload.html
    - _需求：2.3, 2.4, 2.5, 2.6, 2.9_

  - [x] 3.3 编写单元测试：已登录用户访问登录页自动跳转
    - 测试 isLoggedIn 为 true 时页面跳转逻辑
    - _需求：2.9_

- [x] 4. 实现注册页面 register.html
  - [x] 4.1 创建 static/register.html，包含注册表单和导航栏
    - 用户名输入框：autocomplete="username"，配有 label
    - 邮箱输入框：type="email"，autocomplete="email"，配有 label
    - 密码输入框：type="password"，autocomplete="new-password"，配有 label
    - 使用 `<form>` 元素包裹，原生支持 Enter 键提交
    - 错误消息容器使用 aria-live="polite"
    - 字段级错误信息容器（红色内联显示）
    - 提供指向 login.html 的链接："已有账号？立即登录"
    - 引入 auth.js，调用 renderNav() 渲染导航栏
    - _需求：3.1, 3.2, 3.9, 3.10, 7.2, 7.5, 7.8_

  - [x] 4.2 实现注册表单提交逻辑（含客户端验证）
    - 提交前调用 validateUsername、validatePassword、validateEmail 进行客户端验证
    - 验证失败时在对应字段旁边内联显示错误信息，用户修改后自动清除
    - 向 POST /api/register 发送 JSON 请求 { username, email, password }
    - 成功时显示注册成功提示并 2 秒后跳转到 login.html
    - 失败时内联显示 API 返回的错误信息
    - 请求中禁用按钮并显示"注册中…"
    - _需求：3.3, 3.4, 3.5, 3.6, 3.7, 3.8_

  - [x] 4.3 编写属性测试：表单提交请求体完整性（注册）
    - **属性 4：表单提交请求体完整性（注册部分）**
    - **验证需求：3.3**
    - 对任意有效输入，注册表单提交的请求体应包含 username、email、password 字段且值一致

  - [x] 4.4 编写单元测试：注册成功后显示提示并跳转
    - _需求：3.4_

- [x] 5. 实现个人信息与修改密码页面 profile.html
  - [x] 5.1 创建 static/profile.html，包含个人信息展示区和修改密码表单
    - 调用 requireAuth() 进行认证守卫
    - 页面加载时调用 GET /api/user/profile（通过 authFetch）获取并展示用户名、邮箱、注册时间
    - 修改密码表单：旧密码（autocomplete="current-password"）、新密码（autocomplete="new-password"），配有 label
    - 使用 `<form>` 元素包裹，原生支持 Enter 键提交
    - 错误/成功消息容器使用 aria-live="polite"
    - 引入 auth.js，调用 renderNav() 渲染导航栏
    - _需求：5.1, 5.2, 5.3, 5.9, 7.3, 7.6, 7.9_

  - [x] 5.2 实现修改密码表单提交逻辑
    - 提交前验证新密码长度 ≥6 字符
    - 向 PUT /api/user/password 发送 JSON 请求 { old_password, new_password }（通过 authFetch）
    - 成功时显示成功提示并清空密码输入框
    - 失败时内联显示 API 返回的错误信息
    - 请求中禁用按钮并显示"修改中…"
    - _需求：5.4, 5.5, 5.6, 5.7, 5.8_

  - [x] 5.3 编写属性测试：API 错误信息透传显示
    - **属性 5：API 错误信息透传显示**
    - **验证需求：2.5, 3.5, 5.6**
    - 对任意非空错误消息，当 API 返回 { success: false, message: <错误消息> } 时，页面错误容器应包含该消息

  - [x] 5.4 编写属性测试：表单提交请求体完整性（登录 + 修改密码）
    - **属性 4：表单提交请求体完整性（登录 + 修改密码部分）**
    - **验证需求：2.3, 5.4**
    - 对任意有效输入，登录表单请求体应包含 username 和 password；修改密码请求体应包含 old_password 和 new_password

- [x] 6. 检查点 - 确认所有新页面完成
  - 确保所有测试通过，如有问题请向用户确认。

- [x] 7. 改造现有页面：集成导航栏和认证守卫
  - [x] 7.1 修改 static/upload.html：引入 auth.js，添加认证守卫和导航栏改造
    - 在 `<head>` 中引入 auth.js
    - 在页面脚本开头调用 requireAuth()
    - 将现有 `<nav class="nav">` 改造为 flex 布局：左侧 nav-links（上传题目、题目列表、个人中心），右侧 nav-user 容器
    - 添加 role="navigation" 和 aria-label="主导航"
    - 调用 renderNav() 动态填充用户状态
    - _需求：4.4, 4.5, 6.1, 6.4_

  - [x] 7.2 修改 static/list.html：引入 auth.js，添加认证守卫和导航栏改造
    - 与 upload.html 相同的导航栏改造和认证守卫集成
    - _需求：4.4, 4.5, 6.2, 6.4_

  - [x] 7.3 编写属性测试：导航栏用户名渲染一致性
    - **属性 7：导航栏用户名渲染一致性**
    - **验证需求：4.1**
    - 对任意包含用户名的有效 JWT 令牌，renderNav 生成的 HTML 应包含该用户名和退出按钮

  - [x] 7.4 编写单元测试：表单 label 关联和 aria-live 属性
    - 测试所有页面的 label 与 input 关联正确（for 属性匹配 id）
    - 测试错误容器具有 aria-live="polite" 属性
    - _需求：7.1-7.6_

- [x] 8. 追加用户模块样式到 style.css
  - [x] 8.1 在 static/style.css 中追加用户模块相关样式
    - 导航栏 flex 布局：.nav 改为 justify-content: space-between，.nav-links 和 .nav-user 子容器
    - 认证表单卡片样式：.auth-card（居中、最大宽度、卡片背景、阴影）
    - 表单输入框样式：.auth-input（全宽、边框、圆角、聚焦状态）
    - 字段级错误样式：.field-error（红色小字）
    - 个人信息展示样式：.profile-info
    - 导航栏用户状态样式：.nav-user、.nav-username、.nav-logout-btn
    - 响应式适配：视口 <600px 时表单全宽
    - 复用现有设计令牌（颜色、圆角、字体、阴影变量）
    - _需求：8.1-8.7_

- [x] 9. 最终检查点 - 确保所有测试通过
  - 确保所有测试通过，如有问题请向用户确认。

## 说明

- 标记 `*` 的任务为可选任务，可跳过以加快 MVP 进度
- 每个任务引用了具体的需求编号，确保可追溯性
- 检查点任务用于阶段性验证，确保增量开发的正确性
- 属性测试验证通用正确性属性，单元测试验证具体场景和边界情况
- 所有测试文件统一放在 static/auth.test.js 中，使用 fast-check 库
