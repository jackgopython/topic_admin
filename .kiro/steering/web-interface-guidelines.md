---
inclusion: fileMatch
fileMatchPattern: "static/**/*.{html,css,js}"
---

# Web 界面开发指南

> 来源：vercel-labs/web-interface-guidelines (MIT) + Mindrally/skills@accessibility-a11y (Apache-2.0)

## 无障碍（Accessibility）

- 仅图标按钮需要 `aria-label`
- 表单控件需要 `<label>` 或 `aria-label`
- 交互元素需要键盘处理器（`onKeyDown`/`onKeyUp`）
- 操作用 `<button>`，导航用 `<a>` — 不要用 `<div onClick>`
- 图片需要 `alt`（装饰性图片用 `alt=""`）
- 装饰性图标需要 `aria-hidden="true"`
- 异步更新（toast、验证）需要 `aria-live="polite"`
- 语义 HTML 优先于 ARIA
- 标题层级 `<h1>`–`<h6>` 不跳级

## 焦点状态

- 交互元素需要可见焦点样式
- 不要 `outline: none` 除非有替代焦点样式
- 用 `:focus-visible` 而非 `:focus`

## 表单

- 输入框需要 `autocomplete` 和有意义的 `name`
- 使用正确的 `type`（`email`, `tel`, `url`, `number`）
- 不要阻止粘贴（`onPaste` + `preventDefault`）
- 提交按钮在请求开始前保持可用，请求中显示 spinner
- 错误信息内联显示在字段旁边
- placeholder 以 `…` 结尾并展示示例格式
- 未保存更改时导航前警告（`beforeunload`）

## 动画

- 尊重 `prefers-reduced-motion`
- 只动画 `transform`/`opacity`（GPU 友好）
- 不要 `transition: all` — 明确列出属性
- 动画可中断 — 响应用户输入

## 排版

- 用 `…` 不用 `...`
- 加载状态以 `…` 结尾：`"加载中…"`、`"保存中…"`
- 数字列用 `font-variant-numeric: tabular-nums`

## 内容处理

- 文本容器处理长内容：`truncate`、`line-clamp`、`break-words`
- 处理空状态 — 空字符串/数组不要渲染破碎 UI
- 用户生成内容：预期短、中、超长输入

## 图片

- `<img>` 需要明确的 `width` 和 `height`（防止 CLS）
- 折叠下方图片：`loading="lazy"`

## 性能

- 大列表（>50 项）：虚拟化
- 不要在渲染中读取布局（`getBoundingClientRect`、`offsetHeight`）
- 批量 DOM 读写，避免交错

## 导航与状态

- URL 反映状态 — 筛选、标签页、分页放在查询参数中
- 链接用 `<a>` — 支持 Cmd/Ctrl+点击
- 破坏性操作需要确认弹窗或撤销窗口

## 触摸与交互

- `touch-action: manipulation`（防止双击缩放延迟）
- 模态框/抽屉中 `overscroll-behavior: contain`

## 反模式（标记这些）

- `user-scalable=no` 或 `maximum-scale=1` 禁用缩放
- `transition: all`
- `outline: none` 无替代焦点样式
- `<div>` 或 `<span>` 带点击处理器（应该用 `<button>`）
- 无尺寸的图片
- 无 label 的表单输入
- 无 `aria-label` 的图标按钮
