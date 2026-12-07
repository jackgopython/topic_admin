---
inclusion: fileMatch
fileMatchPattern: "**/*.go"
---

# Go 代码风格指南

> 来源：samber/cc-skills-golang@golang-code-style (MIT)

## 核心原则

- "清晰胜于聪明" — Go 谚语
- 超过 ~120 字符的行必须换行，在语义边界处断行
- 4+ 参数的函数调用必须每个参数一行

## 变量声明

- 非零值用 `:=`，零值初始化用 `var`
- 切片和 map 必须显式初始化，不要用 nil（nil map 写入会 panic，nil slice JSON 序列化为 `null`）
- 复合字面量必须使用字段名

```go
var count int              // 零值，后续赋值
name := "default"          // 非零值
users := []User{}          // 始终初始化
m := make(map[string]int, len(items))  // 已知大小时预分配
```

## 控制流

- 错误和边界情况必须先处理（early return），保持主路径最小缩进
- if 体以 return/break/continue 结尾时，必须去掉 else
- 3+ 个操作数的条件必须提取为命名布尔变量
- 同一变量多次比较时用 switch 替代 if-else 链

## 函数设计

- 函数应短小聚焦 — 一个函数一个职责
- 参数不超过 4 个，超过时用 options struct
- 参数顺序：`context.Context` 在前，输入参数，输出目标
- 小类型（string, int, bool, time.Time）传值，需要修改或大结构体（~128+ 字节）传指针

## 代码组织

- 相关声明分组：类型、构造函数、方法放一起
- 顺序：包文档、imports、常量、类型、构造函数、方法、辅助函数
- 每个文件一个主要类型
- 积极使用未导出标识符 — 导出容易，取消导出是破坏性变更

## 字符串处理

- 简单转换用 `strconv`（更快），复杂格式化用 `fmt.Sprintf`
- 错误消息中用 `%q` 使字符串边界可见
- 循环拼接用 `strings.Builder`，简单拼接用 `+`
