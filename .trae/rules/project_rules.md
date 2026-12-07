# Project Rules

## CSS 打印样式规则

### print-only 元素禁止嵌套在固定尺寸容器内

当需要添加仅打印可见的内容（`@media print` 显示、屏幕隐藏）时，**必须**将 print-only 元素作为固定尺寸容器外的兄弟元素，不可嵌套在内部。

❌ 错误做法 — print-only span 嵌套在固定宽度的 div 内，打印时受 `width`/`overflow` 约束无法正确显示：
```html
<div class="problem-index">${index}<span class="print-id">(${id})</span></div>
```

✅ 正确做法 — print-only 元素独立放置，避免容器尺寸限制：
```html
<div class="problem-index">${index}</div><span class="print-id">(${id})</span>
```

CSS 配合：
```css
.print-id { display: none; }          /* 屏幕隐藏 */

@media print {
  .print-id { display: inline; }      /* 打印显示 */
}
```

### 打印样式调试

- Go `http.FileServer` 直接从磁盘读取文件，无需重启服务器
- 浏览器可能缓存 CSS 文件，修改后使用 `Ctrl+F5`（强制刷新）或添加 URL 查询参数（如 `?v=2`）绕过缓存
- 可用浏览器开发者工具 → Rendering → Emulate CSS media type → print 预览效果

## 双渲染路径

项目存在两套题目展示路径，修改时需注意影响范围：

| 路径 | 渲染方式 | 文件 |
|------|---------|------|
| `/static/list.html` | 前端 JS 动态渲染 + window.print() | `static/list.html` + `static/style.css` |
| `/problems` | 后端 Go `renderTopics()` 生成 HTML | `handler/subject_topic_handler.go` |

## 浏览器缓存处理

- 静态资源修改后可能被浏览器缓存，建议用户在 `/static/list.html` 地址后添加随机参数强制刷新
- 开发阶段可在服务端添加 `Cache-Control: no-cache` 响应头（仅静态文件）

## 批量操作设计规范

### 两步提交模式

批量操作类功能**必须**采用"预览→确认"两步模式：先展示操作结果让用户确认，再执行实际操作，避免误操作。

- 第一步 API（如 `/preview`）：仅解析/拆分，不写入数据库，返回预览数据
- 第二步 API（如 `/confirm`）：用户确认后才执行实际操作（入库/删除等）
- 前端需在预览界面清晰展示操作结果，并提供"确认"和"取消"按钮

### 批量操作中允许逐条跳过

批量操作预览界面**应**为每条记录提供"跳过"选项，让用户可以排除不需要的条目，而非全量操作或全量取消。

## 对话结束规则

每次对话结束时，必须执行以下操作：

1. **总结对话内容**：简要回顾本次对话涉及的任务、修改的文件和关键决策。
2. **提取可复用规则**：从对话中识别出具有长期价值的编码规范、注意事项或经验教训，将其提炼为可复用的规则。
3. **询问是否入库**：向用户列出提取的规则，询问是否要添加到 `project_rules.md` 中。若用户确认，则追加到本文件。