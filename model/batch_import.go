package model

// BatchImportPreviewRequest 批量导入预览请求体
type BatchImportPreviewRequest struct {
	Content   string `json:"content"`   // HTML 内容（用户粘贴的完整 HTML 片段）
	Delimiter string `json:"delimiter"` // 用户指定的分隔符（如 "---"、"===" 等）
	Several   int    `json:"several"`   // 默认年级（0-12）
	TagIDs    []int  `json:"tag_ids"`   // 批量关联的标签 ID 列表
}

// BatchImportConfirmRequest 批量导入确认请求体
type BatchImportConfirmRequest struct {
	Questions []BatchImportQuestion `json:"questions"` // 用户确认后的题目列表
	Several   int                   `json:"several"`   // 默认年级
	TagIDs    []int                 `json:"tag_ids"`   // 批量关联的标签 ID 列表
}

// BatchImportQuestion 单道待确认/入库的题目
type BatchImportQuestion struct {
	Index            int     `json:"index"`                       // 题目序号
	ExerciseProblems string  `json:"exercise_problems"`           // 题目 HTML 内容
	Answer           *string `json:"answer,omitempty"`            // 答案（可选）
	Several          int     `json:"several"`                     // 年级
	Skip             bool    `json:"skip,omitempty"`              // 用户标记跳过此题
}

// ParsedQuestion 解析后的单道题目（预览返回）
type ParsedQuestion struct {
	Index            int     `json:"index"`                       // 题目在原文中的序号（从 1 开始）
	ExerciseProblems string  `json:"exercise_problems"`           // 题目 HTML 内容（标签完整，可直接存入数据库）
	Answer           *string `json:"answer,omitempty"`            // 答案（可选，HTML 格式）
	Several          int     `json:"several"`                     // 年级
}

// QuestionImportResult 单题导入结果
type QuestionImportResult struct {
	Index   int    `json:"index"`             // 题目序号
	Success bool   `json:"success"`           // 是否成功
	ID      int    `json:"id,omitempty"`      // 成功时返回的数据库 ID
	Error   string `json:"error,omitempty"`   // 失败时的错误信息
	Content string `json:"content,omitempty"` // 失败时返回的题目摘要（便于用户定位）
	Skip    bool   `json:"skip,omitempty"`    // 是否被用户跳过
}

// BatchImportResponse 批量导入响应
type BatchImportResponse struct {
	Total     int                    `json:"total"`     // 解析出的题目总数
	Succeeded int                    `json:"succeeded"` // 成功导入数量
	Failed    int                    `json:"failed"`    // 失败数量
	Skipped   int                    `json:"skipped"`   // 跳过数量
	Results   []QuestionImportResult `json:"results"`   // 每题的导入结果
}
