package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/quick"

	"topic_admin/model"
)

// **Validates: Requirements 1.1, 1.3, 2.1, 2.3**
// Property 1: Bug Condition - 题目入库缺失 user_id 关联
//
// 本测试在未修复代码上预期失败，证明 bug 存在。
// 修复后预期通过，证明 bug 已修复。

// TestBugCondition_SubjectTopicHasUserIDField 验证 SubjectTopic 结构体是否有 UserID 字段
// Bug 条件：SubjectTopic 缺少 UserID 字段，导致无法承载用户关联信息
func TestBugCondition_SubjectTopicHasUserIDField(t *testing.T) {
	// 属性：对于任意 userID > 0，SubjectTopic 结构体必须有 UserID int 字段
	f := func(userID uint16) bool {
		if userID == 0 {
			return true // 跳过 0 值
		}

		st := model.SubjectTopic{}
		typ := reflect.TypeOf(st)

		// 断言：UserID 字段必须存在
		field, ok := typ.FieldByName("UserID")
		if !ok {
			return false // Bug 条件：字段不存在
		}

		// 断言：字段类型必须为 int
		if field.Type.Kind() != reflect.Int {
			return false
		}

		// 断言：JSON tag 必须为 "user_id"
		jsonTag := field.Tag.Get("json")
		if !strings.HasPrefix(jsonTag, "user_id") {
			return false
		}

		return true
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("SubjectTopic 缺少 UserID 字段（反例: %v）— 证明 bug 存在：模型层无法承载用户关联", err)
	}
}

// TestBugCondition_InsertWithTxIncludesUserID 验证 InsertWithTx SQL 是否包含 user_id
// Bug 条件：INSERT 语句不包含 user_id 列，导致入库时不记录上传者
func TestBugCondition_InsertWithTxIncludesUserID(t *testing.T) {
	// 读取仓储源码，检查 InsertWithTx 的 SQL 是否包含 user_id
	content, err := os.ReadFile("repository/subject_topic_repository.go")
	if err != nil {
		t.Fatalf("无法读取仓储文件: %v", err)
	}

	src := string(content)

	// 属性：对于任意 userID > 0 的入库请求，INSERT SQL 必须包含 user_id
	f := func(userID uint16) bool {
		if userID == 0 {
			return true
		}

		// 查找 InsertWithTx 函数体中的 SQL
		idx := strings.Index(src, "func (r *subjectTopicRepository) InsertWithTx")
		if idx < 0 {
			return false // 函数不存在
		}

		// 提取函数体（从函数签名到下一个顶层函数）
		funcBody := src[idx:]
		nextFunc := strings.Index(funcBody[1:], "\nfunc ")
		if nextFunc > 0 {
			funcBody = funcBody[:nextFunc+1]
		}

		// 断言：INSERT SQL 必须包含 user_id 列
		if !strings.Contains(funcBody, "user_id") {
			return false // Bug 条件：SQL 不包含 user_id
		}

		return true
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("InsertWithTx SQL 不包含 user_id（反例: %v）— 证明 bug 存在：入库时不记录上传者", err)
	}
}

// TestBugCondition_QueryParamsHasUserIDField 验证 QueryParams 是否有 UserID 字段
// Bug 条件：QueryParams 缺少 UserID 字段，导致无法按用户过滤查询
func TestBugCondition_QueryParamsHasUserIDField(t *testing.T) {
	// 属性：对于任意 userID > 0 的查询请求，QueryParams 必须有 UserID *int 字段
	f := func(userID uint16) bool {
		if userID == 0 {
			return true
		}

		qp := model.QueryParams{}
		typ := reflect.TypeOf(qp)

		// 断言：UserID 字段必须存在
		field, ok := typ.FieldByName("UserID")
		if !ok {
			return false // Bug 条件：字段不存在
		}

		// 断言：字段类型必须为 *int（指针，表示可选参数）
		if field.Type.Kind() != reflect.Ptr || field.Type.Elem().Kind() != reflect.Int {
			return false
		}

		return true
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("QueryParams 缺少 UserID 字段（反例: %v）— 证明 bug 存在：无法按用户过滤查询", err)
	}
}

// TestBugCondition_ConfirmRouteHasAuthMiddleware 验证 /api/confirm 路由是否经过 AuthMiddleware
// Bug 条件：/api/confirm 路由未经过认证中间件，context 中没有用户信息
func TestBugCondition_ConfirmRouteHasAuthMiddleware(t *testing.T) {
	// 读取 main.go 源码，检查 /api/confirm 路由注册
	content, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("无法读取 main.go: %v", err)
	}

	src := string(content)

	// 属性：/api/confirm 路由必须包裹 AuthMiddleware
	f := func(userID uint16) bool {
		if userID == 0 {
			return true
		}

		// 查找 /api/confirm 路由注册行
		lines := strings.Split(src, "\n")
		for _, line := range lines {
			if strings.Contains(line, `"/api/confirm"`) {
				// 断言：该行必须包含 AuthMiddleware
				if !strings.Contains(line, "AuthMiddleware") {
					return false // Bug 条件：路由未经过认证中间件
				}
				return true
			}
		}

		return false // 路由未找到
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("/api/confirm 路由未经过 AuthMiddleware（反例: %v）— 证明 bug 存在：context 中没有用户信息", err)
	}
}

// TestBugCondition_ConfirmExtractsUserIDFromContext 验证 Confirm 方法是否从 context 提取 user_id
// Bug 条件：Confirm 方法未从请求 context 提取 user_id
func TestBugCondition_ConfirmExtractsUserIDFromContext(t *testing.T) {
	// 读取 handler 源码，检查 Confirm 方法是否提取 context 中的 userID
	content, err := os.ReadFile("handler/upload_handler.go")
	if err != nil {
		t.Fatalf("无法读取 upload_handler.go: %v", err)
	}

	src := string(content)

	// 使用 AST 解析找到 Confirm 方法体
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "handler/upload_handler.go", content, 0)
	if err != nil {
		t.Fatalf("无法解析 upload_handler.go: %v", err)
	}

	// 查找 Confirm 方法的起止位置
	var confirmStart, confirmEnd int
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Confirm" {
			continue
		}
		confirmStart = fset.Position(fn.Pos()).Offset
		confirmEnd = fset.Position(fn.End()).Offset
		break
	}

	if confirmStart == 0 && confirmEnd == 0 {
		t.Fatal("未找到 Confirm 方法")
	}

	confirmBody := src[confirmStart:confirmEnd]

	// 属性：对于任意 userID > 0，Confirm 方法必须从 context 提取 userID
	f := func(userID uint16) bool {
		if userID == 0 {
			return true
		}

		// 断言：Confirm 方法体必须包含从 context 提取 userID 的代码
		hasContextExtraction := strings.Contains(confirmBody, "ContextKeyUserID") ||
			strings.Contains(confirmBody, "userID") ||
			strings.Contains(confirmBody, "UserID")

		// 断言：必须将 userID 设置到 topic 对象
		hasUserIDAssignment := strings.Contains(confirmBody, "topic.UserID") ||
			strings.Contains(confirmBody, "UserID:")

		return hasContextExtraction && hasUserIDAssignment
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("Confirm 方法未从 context 提取 user_id（反例: %v）— 证明 bug 存在：入库时不关联用户", err)
	}
}

// TestBugCondition_FindAllSupportsUserIDFilter 验证 FindAll 是否支持按 user_id 过滤
// Bug 条件：FindAll 查询不支持按 user_id 过滤
func TestBugCondition_FindAllSupportsUserIDFilter(t *testing.T) {
	// 读取仓储源码
	content, err := os.ReadFile("repository/subject_topic_repository.go")
	if err != nil {
		t.Fatalf("无法读取仓储文件: %v", err)
	}

	src := string(content)

	// 查找 FindAll 函数体
	idx := strings.Index(src, "func (r *subjectTopicRepository) FindAll")
	if idx < 0 {
		t.Fatal("未找到 FindAll 方法")
	}

	funcBody := src[idx:]
	nextFunc := strings.Index(funcBody[1:], "\nfunc ")
	if nextFunc > 0 {
		funcBody = funcBody[:nextFunc+1]
	}

	// 属性：对于任意 userID > 0 的查询，FindAll 必须支持 user_id 过滤
	f := func(userID uint16) bool {
		if userID == 0 {
			return true
		}

		// 断言：FindAll 方法体必须包含 user_id 过滤逻辑
		hasUserIDFilter := strings.Contains(funcBody, "user_id") ||
			strings.Contains(funcBody, "UserID")

		return hasUserIDFilter
	}

	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Errorf("FindAll 不支持按 user_id 过滤（反例: %v）— 证明 bug 存在：查询时 user_id 参数被忽略", err)
	}
}
