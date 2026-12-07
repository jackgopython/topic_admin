---
inclusion: fileMatch
fileMatchPattern: "**/*_test.go"
---

# Go 测试最佳实践

> 来源：samber/cc-skills-golang@golang-testing (MIT)

## 核心规则

1. 表驱动测试必须使用命名子测试 — 每个用例需要 `name` 字段传给 `t.Run`
2. 集成测试必须使用构建标签（`//go:build integration`）与单元测试分离
3. 测试不得依赖执行顺序 — 每个测试必须可独立运行
4. 独立测试应尽可能使用 `t.Parallel()`
5. 绝不测试实现细节 — 测试可观察行为和公共 API 契约
6. 有 goroutine 的包应在 `TestMain` 中使用 `goleak.VerifyTestMain` 检测泄漏
7. Mock 接口，不要 mock 具体类型
8. 单元测试保持快速（< 1ms），集成测试用构建标签

## 表驱动测试

```go
func TestCalculatePrice(t *testing.T) {
    tests := []struct {
        name     string
        quantity int
        expected float64
    }{
        {"单个商品", 1, 10.0},
        {"批量折扣", 100, 900.0},
        {"零数量", 0, 0.0},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got := CalculatePrice(tt.quantity, 10.0)
            if got != tt.expected {
                t.Errorf("CalculatePrice(%d) = %.2f, 期望 %.2f", tt.quantity, got, tt.expected)
            }
        })
    }
}
```

## 命名约定

```go
func TestAdd(t *testing.T) { ... }                // 函数测试
func TestMyStruct_MyMethod(t *testing.T) { ... }  // 方法测试
func BenchmarkAdd(b *testing.B) { ... }            // 基准测试
func ExampleAdd() { ... }                          // 示例
```

## 常用命令

```bash
go test ./...                          # 全部测试
go test -run TestName ./...            # 指定测试
go test -race ./...                    # 竞态检测
go test -cover ./...                   # 覆盖率
go test -bench=. -benchmem ./...       # 基准测试
go test -tags=integration ./...        # 集成测试
```
