package model

import (
	"errors"
	"time"
)

// 题目领域错误
var (
	// ErrTopicNotFound 题目不存在或不属于当前用户
	ErrTopicNotFound = errors.New("题目未找到")
)

// SubjectTopic 题目模型
type SubjectTopic struct {
	ID               int       `json:"id"`
	ExerciseProblems string    `json:"exercise_problems"`
	Answer           *string   `json:"answer"`
	Several          int       `json:"several"`
	Right            int       `json:"right"`
	UserID           int       `json:"user_id"` // 上传者用户 ID
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	Tags             []Tag     `json:"tags,omitempty"` // 关联的知识点标签列表
}

// QueryParams 查询参数
type QueryParams struct {
	Several   *int
	Right     *int
	StartDate string
	EndDate   string
	TagID     *int    // 按知识点标签 ID 筛选
	UserID    *int    // 按上传者用户 ID 筛选
	Keyword   *string // 按题目内容关键词模糊搜索
	Page      int     // 分页页码，从 1 开始，0 表示不分页（默认按 1 处理）
	PageSize  int     // 每页条数，0 表示使用默认值
}

// PagedTopics 分页题目列表响应
type PagedTopics struct {
	Items    []SubjectTopic `json:"items"`
	Total    int            `json:"total"`     // 符合筛选条件的总条数
	Page     int            `json:"page"`      // 当前页码
	PageSize int            `json:"page_size"` // 每页条数
}

// APIResponse 通用 API JSON 响应
type APIResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}
