---
inclusion: fileMatch
fileMatchPattern: "**/repository/*.go"
---

# Go 数据库最佳实践

> 来源：samber/cc-skills-golang@golang-database (MIT)

## 核心规则

1. 使用 sqlx 或 pgx，不用 ORM — ORM 隐藏 SQL，生成不可预测的查询
2. 查询必须使用参数化占位符 — 绝不拼接用户输入到 SQL 字符串
3. Context 必须传递给所有数据库操作 — 使用 `*Context` 方法变体
4. `sql.ErrNoRows` 必须显式处理 — 用 `errors.Is` 区分"未找到"和真实错误
5. Rows 迭代后必须关闭 — `QueryContext` 后立即 `defer rows.Close()`
6. 不返回行的语句绝不用 `db.Query` — 用 `db.Exec`（Query 返回的 *Rows 不关闭会泄漏连接）
7. 多语句操作使用事务
8. 读取后要修改的数据使用 `SELECT ... FOR UPDATE`

## 参数化查询

```go
// 坏 — SQL 注入漏洞
query := fmt.Sprintf("SELECT * FROM users WHERE email = '%s'", email)

// 好 — 参数化（PostgreSQL）
err := db.GetContext(ctx, &user, "SELECT id, name FROM users WHERE email = $1", email)

// 好 — 参数化（MySQL）
err := db.GetContext(ctx, &user, "SELECT id, name FROM users WHERE email = ?", email)
```

## 错误处理

```go
func GetUser(ctx context.Context, id string) (*User, error) {
    var user User
    err := db.GetContext(ctx, &user, "SELECT id, name FROM users WHERE id = $1", id)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, ErrUserNotFound  // 转换为领域错误
        }
        return nil, fmt.Errorf("查询用户 %s: %w", id, err)
    }
    return &user, nil
}
```

## 始终关闭 rows

```go
rows, err := db.QueryContext(ctx, "SELECT id, name FROM users")
if err != nil {
    return fmt.Errorf("查询用户: %w", err)
}
defer rows.Close()

for rows.Next() { /* ... */ }
if err := rows.Err(); err != nil {  // 迭代后始终检查
    return fmt.Errorf("迭代用户: %w", err)
}
```

## 连接池配置

```go
db.SetMaxOpenConns(25)
db.SetMaxIdleConns(10)
db.SetConnMaxLifetime(5 * time.Minute)
db.SetConnMaxIdleTime(1 * time.Minute)
```

## NULLable 列

用指针字段（`*string`, `*int`）或 `sql.NullXxx` 类型处理。

## 迁移

使用外部迁移工具（golang-migrate、Flyway、Atlas），不要手写或 AI 生成迁移 SQL。
