/**
 * auth.js — 前端认证工具模块
 * 提供令牌管理、用户状态判断、认证请求、导航栏渲染、客户端验证等全局函数
 * 所有页面通过 <script src="auth.js"></script> 引入
 */

// ===== 令牌管理 =====

/** 存储 JWT 令牌到 localStorage */
function saveToken(token) {
  localStorage.setItem('token', token);
}

/** 读取 JWT 令牌，无则返回 null */
function getToken() {
  return localStorage.getItem('token');
}

/** 清除 JWT 令牌 */
function removeToken() {
  localStorage.removeItem('token');
}

/** Base64Url 解码（JWT payload 使用此编码），支持 UTF-8 */
function base64UrlDecode(str) {
  var base64 = str.replace(/-/g, '+').replace(/_/g, '/');
  while (base64.length % 4) {
    base64 += '=';
  }
  var binary = atob(base64);
  var bytes = new Uint8Array(binary.length);
  for (var i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return new TextDecoder('utf-8').decode(bytes);
}

/** 判断用户是否已登录（令牌存在且未过期） */
function isLoggedIn() {
  var token = getToken();
  if (!token) return false;
  try {
    var parts = token.split('.');
    if (parts.length < 3) {
      return false;
    }
    var payload = JSON.parse(base64UrlDecode(parts[1]));
    // 检查 exp 字段（Unix 秒），过期则清除令牌
    if (payload.exp && payload.exp < Date.now() / 1000) {
      removeToken();
      return false;
    }
    return true;
  } catch (e) {
    return false;
  }
}

// ===== HTML 转义 =====

/** 转义 HTML 特殊字符，用于把纯文本安全拼接进 innerHTML / 属性值 */
function escapeHTML(str) {
  return String(str == null ? '' : str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

// ===== 用户名解析 =====

/** 从 JWT payload 中解析用户名，解析失败返回空字符串 */
function getUsername() {
  try {
    var token = getToken();
    if (!token) return '';
    var parts = token.split('.');
    if (parts.length < 3) return '';
    var payload = JSON.parse(base64UrlDecode(parts[1]));
    return payload.username || '';
  } catch (e) {
    return '';
  }
}

// ===== 认证请求 =====

/** 自动附加 Authorization 头部的 fetch 封装 */
async function authFetch(url, options) {
  try {
    options = options || {};
    options.headers = options.headers || {};
    var token = getToken();
    if (token) {
      options.headers['Authorization'] = 'Bearer ' + token;
    }
    var response = await fetch(url, options);
    if (response.status === 401) {
      removeToken();
      window.location.href = 'login.html';
      return response;
    }
    return response;
  } catch (e) {
    alert('网络错误，请检查连接后重试');
    throw e;
  }
}

// ===== 登出与认证守卫 =====

/** 登出：清除令牌并重定向到登录页 */
function logout() {
  removeToken();
  window.location.href = 'login.html';
}

/** 认证守卫：未登录时重定向到登录页，在页面 script 中同步调用 */
function requireAuth() {
  if (!isLoggedIn()) {
    window.location.href = 'login.html';
  }
}

// ===== 导航栏渲染 =====

/** 根据登录状态渲染导航栏右侧内容 */
function renderNav() {
  var navUser = document.getElementById('navUser');
  if (!navUser) return;
  navUser.textContent = '';
  if (isLoggedIn()) {
    var username = getUsername();
    var span = document.createElement('span');
    span.className = 'nav-username';
    span.textContent = username;
    var btn = document.createElement('button');
    btn.className = 'nav-logout-btn';
    btn.textContent = '退出';
    btn.onclick = logout;
    navUser.appendChild(span);
    navUser.appendChild(btn);
  } else {
    var a = document.createElement('a');
    a.href = 'login.html';
    a.textContent = '登录';
    navUser.appendChild(a);
  }
}

// ===== 客户端验证 =====

/**
 * 验证用户名：长度 3-50 字符
 * @returns {{ valid: boolean, message: string }}
 */
function validateUsername(username) {
  if (!username || username.length < 3 || username.length > 50) {
    return { valid: false, message: '用户名长度必须在 3-50 个字符之间' };
  }
  return { valid: true, message: '' };
}

/**
 * 验证密码：长度 ≥6 字符
 * @returns {{ valid: boolean, message: string }}
 */
function validatePassword(password) {
  if (!password || password.length < 6) {
    return { valid: false, message: '密码长度不能少于 6 个字符' };
  }
  // 与后端一致：bcrypt 最多处理 72 字节（UTF-8）
  if (new TextEncoder().encode(password).length > 72) {
    return { valid: false, message: '密码过长，最多 72 字节（约 72 个英文字符或 24 个汉字）' };
  }
  return { valid: true, message: '' };
}

/**
 * 验证邮箱：符合邮箱格式正则
 * @returns {{ valid: boolean, message: string }}
 */
function validateEmail(email) {
  var emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  if (!email || !emailRegex.test(email)) {
    return { valid: false, message: '邮箱格式不正确' };
  }
  return { valid: true, message: '' };
}
