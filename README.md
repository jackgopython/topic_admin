# 数学题目管理系统

一个用来整理数学题（错题本）的小型 Web 应用。后端用 Go 标准库 `net/http` 写成，数据存放在 PostgreSQL，前端是 `static/` 目录下的纯 HTML + JavaScript 页面，公式用 MathJax 渲染。

## 功能

- **用户**：注册、登录（JWT）、个人中心、修改密码。每个用户只能看到和修改自己的题目。
- **上传题目**（`/static/upload.html`）
  - 图片裁剪：旋转、翻转、裁剪题目图片，裁剪结果可以复制成 HTML。
  - 手动输入：直接写题目 HTML，支持 `\(...\)` 和 `$$...$$` 包裹的 LaTeX 公式，可以先预览再入库。
  - 批量导入：粘贴含多道题的 HTML，按分隔符（默认 `---`）拆分，先预览拆分结果，可逐题跳过，确认后再入库。
- **题目列表**（`/static/list.html`）
  - 按年级、做对状态、知识点标签、日期范围、关键词筛选，可选每页条数。
  - 显示或隐藏答案，录入答案，编辑题目和标签，删除题目。
  - 标记做对或做错，支持按题目 ID 批量标记和"全部标记做对"。
  - 薄弱知识点统计。
  - 另存为 PDF（浏览器打印）。

## 环境要求

- Go 1.25 及以上
- PostgreSQL

## 快速开始

1. 创建数据库（库名默认是 `study`）：

   ```sql
   CREATE DATABASE study;
   ```

   首次启动时，程序会自动创建 `topic` schema 和所需的表，已有的表不会被改动。

2. 在项目根目录新建 `.env` 文件，或直接设置环境变量。`JWT_SECRET` 必须设置，长度至少 32 字节，否则程序会拒绝启动：

   ```bash
   JWT_SECRET=请替换为至少32字节的随机字符串
   DB_PASSWORD=你的数据库密码
   ```

   `.env` 已被 `.gitignore` 忽略，不会被提交。注意：`go run` 不会自动读取 `.env`，只有用 VS Code 调试配置（`.vscode/launch.json`）启动时才会加载。命令行启动请先导出环境变量。

3. 启动服务：

   ```bash
   go run main.go
   ```

   打开 <http://localhost:8181>，注册账号后即可使用。

## 配置项

所有配置都从环境变量读取：

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `JWT_SECRET` | 无，必须设置 | JWT 签名密钥，至少 32 字节 |
| `DB_HOST` | `localhost` | 数据库地址 |
| `DB_PORT` | `5432` | 数据库端口 |
| `DB_USER` | `postgres` | 数据库用户 |
| `DB_PASSWORD` | `root` | 数据库密码，默认值仅供本地开发 |
| `DB_NAME` | `study` | 数据库名 |
| `DB_SSLMODE` | `disable` | SSL 模式 |
| `SERVER_PORT` | `8181` | 服务端口 |
| `DB_MAX_OPEN_CONNS` | `25` | 最大打开连接数 |
| `DB_MAX_IDLE_CONNS` | `10` | 最大空闲连接数 |
| `DB_CONN_MAX_LIFETIME_MIN` | `5` | 连接最长存活时间（分钟） |
| `DB_CONN_MAX_IDLE_TIME_MIN` | `1` | 连接最长空闲时间（分钟） |

## 接口

除注册、登录和健康检查外，所有接口都需要在请求头带上 `Authorization: Bearer <token>`。

| 路径 | 说明 |
|------|------|
| `POST /api/register` | 注册（按 IP 限流） |
| `POST /api/login` | 登录（按 IP 限流） |
| `GET /api/health` | 健康检查，同时检测数据库连接 |
| `GET /api/user/profile` | 当前用户信息 |
| `PUT /api/user/password` | 修改密码 |
| `GET /api/problems` | 题目列表（支持筛选和分页） |
| `PUT /api/problems/{id}` | 修改题目内容 |
| `DELETE /api/problems/{id}` | 删除题目 |
| `PUT /api/problems/{id}/right` | 修改做对状态 |
| `PUT /api/problems/{id}/answer` | 录入答案 |
| `PUT /api/problems/batch/right` | 批量修改做对状态 |
| `GET/PUT /api/problems/{id}/tags` | 查询或设置题目标签 |
| `POST /api/confirm` | 单题入库 |
| `POST /api/batch-import/preview` | 批量导入预览（不写库） |
| `POST /api/batch-import/confirm` | 批量导入确认（写库） |
| `GET/POST /api/tags` | 标签列表、新建标签 |
| `GET /api/tags/stats` | 标签统计（薄弱知识点） |
| `DELETE /api/tags/{id}` | 删除标签 |

## 目录结构

```
├── main.go          # 入口：路由、中间件、优雅关闭
├── config/          # 配置加载、数据库连接与建表迁移
├── handler/         # HTTP 处理器、JWT 认证、限流
├── repository/      # 数据库访问
├── model/           # 数据结构
└── static/          # 前端页面
```

## 测试

```bash
go test ./...
```

测试不需要连接数据库。
