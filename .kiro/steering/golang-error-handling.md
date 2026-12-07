---
inclusion: fileMatch
fileMatchPattern: "**/*.go"
---

# Go 错误处理指南

> 来源：samber/cc-skills-golang@golang-error-handling (MIT)

## 核心规则

1. 返回的错误必须始终检查 — 绝不用 `_` 丢弃
2. 错误必须用 `fmt.Errorf("{上下文}: %w", err)` 包装上下文
3. 错误字符串必须小写，无尾部标点
4. 内部用 `%w`，系统边界用 `%v` 控制错误链暴露
5. 必须用 `errors.Is` 和 `errors.As`，不要直接比较或类型断言
6. 错误必须要么记录日志要么返回，绝不两者都做（单次处理规则）
7. 预期条件用哨兵错误，携带数据用自定义错误类型
8. 绝不用 `panic` 处理预期错误 — 仅用于真正不可恢复的状态
9. 错误消息保持低基数 — 不要在错误字符串中插入变量数据（ID、路径），作为结构化属性附加

## 错误包装模式

```go
// 好 — 添加上下文
return fmt.Errorf("查询用户 %s: %w", id, err)

// 好 — 区分"未找到"和真实错误
if errors.Is(err, sql.ErrNoRows) {
    return nil, ErrUserNotFound
}

// 坏 — 同时记录和返回
log.Printf("错误: %v", err)  // 不要这样
return err                    // 选择其中一个
```

## 结构化日志（slog）

```go
// 好 — 结构化错误日志
slog.Error("处理请求失败",
    "error", err,
    "user_id", userID,
    "request_id", reqID,
)

// 坏 — 非结构化日志
log.Printf("处理请求失败: %v, 用户: %s", err, userID)
```

## 绝不向用户暴露技术错误

将内部错误转换为用户友好消息，技术细节单独记录日志。
