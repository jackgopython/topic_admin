package model

import "time"

// Tag 知识点标签模型
type Tag struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// TagStats 知识点统计数据
type TagStats struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Total   int    `json:"total"`   // 关联题目总数
	Wrong   int    `json:"wrong"`   // 未做对数量
	Correct int    `json:"correct"` // 已做对数量
}
