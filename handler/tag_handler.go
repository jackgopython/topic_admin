package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"topic_admin/model"
	"topic_admin/repository"
)

// maxTagNameLen 标签名称最大字符数，与 topic.tag.name VARCHAR(100) 一致
const maxTagNameLen = 100

// TagHandler 标签管理处理器
type TagHandler struct {
	tagRepo   repository.TagRepository
	topicRepo repository.SubjectTopicRepository
}

// NewTagHandler 创建标签处理器实例
func NewTagHandler(tagRepo repository.TagRepository, topicRepo repository.SubjectTopicRepository) *TagHandler {
	return &TagHandler{tagRepo: tagRepo, topicRepo: topicRepo}
}

// HandleTags 路由分发：GET /api/tags（列表）和 POST /api/tags（创建）
func (h *TagHandler) HandleTags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch r.Method {
	case http.MethodGet:
		h.listTags(w, r)
	case http.MethodPost:
		h.createTag(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
	}
}

// listTags 获取所有标签列表
func (h *TagHandler) listTags(w http.ResponseWriter, r *http.Request) {
	tags, err := h.tagRepo.FindAllTags(r.Context())
	if err != nil {
		log.Printf("查询标签列表失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}
	if tags == nil {
		tags = []model.Tag{}
	}
	encodeJSON(w, model.APIResponse{Success: true, Message: "ok", Data: tags})
}

// createTag 创建新标签
func (h *TagHandler) createTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "请求参数格式错误"})
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "标签名称不能为空"})
		return
	}
	// 与表结构 VARCHAR(100) 对齐（PostgreSQL 按字符计数）
	if utf8.RuneCountInString(name) > maxTagNameLen {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "标签名称不能超过 100 个字符"})
		return
	}

	tag, err := h.tagRepo.CreateTag(r.Context(), name)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicateTag) {
			w.WriteHeader(http.StatusConflict)
			encodeJSON(w, model.APIResponse{Success: false, Message: "标签已存在"})
			return
		}
		log.Printf("创建标签失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	w.WriteHeader(http.StatusCreated)
	encodeJSON(w, model.APIResponse{Success: true, Message: "创建成功", Data: tag})
}

// HandleTagDelete 处理 DELETE /api/tags/{id}
func (h *TagHandler) HandleTagDelete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	// 解析路径中的 ID：/api/tags/{id}
	const prefix = "/api/tags/"
	path := r.URL.Path
	if len(path) <= len(prefix) {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少标签 ID"})
		return
	}
	idStr := path[len(prefix):]
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "无效的标签 ID"})
		return
	}

	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	if err := h.tagRepo.DeleteTag(r.Context(), id, userID); err != nil {
		if errors.Is(err, repository.ErrTagNotFound) {
			w.WriteHeader(http.StatusNotFound)
			encodeJSON(w, model.APIResponse{Success: false, Message: "标签不存在"})
			return
		}
		if errors.Is(err, repository.ErrTagInUseByOthers) {
			w.WriteHeader(http.StatusConflict)
			encodeJSON(w, model.APIResponse{Success: false, Message: "该标签正被其他用户使用，无法删除"})
			return
		}
		log.Printf("删除标签失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	encodeJSON(w, model.APIResponse{Success: true, Message: "删除成功"})
}

// HandleProblemTags 路由分发：GET/PUT /api/problems/{id}/tags
func (h *TagHandler) HandleProblemTags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// 从认证 context 提取当前用户
	currentUserID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	// 解析路径中的题目 ID：/api/problems/{id}/tags
	const prefix = "/api/problems/"
	const suffix = "/tags"
	path := r.URL.Path
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "无效的请求路径"})
		return
	}
	idStr := path[len(prefix) : len(path)-len(suffix)]
	problemID, err := strconv.Atoi(idStr)
	if err != nil || problemID <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "无效的题目 ID"})
		return
	}

	// 校验题目归属当前用户
	topic, err := h.topicRepo.FindByID(r.Context(), problemID)
	if err != nil {
		if errors.Is(err, model.ErrTopicNotFound) {
			w.WriteHeader(http.StatusNotFound)
			encodeJSON(w, model.APIResponse{Success: false, Message: "题目不存在"})
			return
		}
		log.Printf("查询题目失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}
	if topic.UserID != currentUserID {
		// 注：返回 404 而非 403，避免向越权探测者泄漏题目存在性（有意为之）
		w.WriteHeader(http.StatusNotFound)
		encodeJSON(w, model.APIResponse{Success: false, Message: "题目不存在"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getProblemTags(w, r, problemID)
	case http.MethodPut:
		h.updateProblemTags(w, r, problemID)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
	}
}

// getProblemTags 获取题目关联的标签
func (h *TagHandler) getProblemTags(w http.ResponseWriter, r *http.Request, problemID int) {
	tags, err := h.tagRepo.GetProblemTags(r.Context(), problemID)
	if err != nil {
		log.Printf("查询题目标签失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}
	if tags == nil {
		tags = []model.Tag{}
	}
	encodeJSON(w, model.APIResponse{Success: true, Message: "ok", Data: tags})
}

// updateProblemTags 更新题目的标签关联
func (h *TagHandler) updateProblemTags(w http.ResponseWriter, r *http.Request, problemID int) {
	var req struct {
		TagIDs []int `json:"tag_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "请求参数格式错误"})
		return
	}

	// 验证标签 ID 有效性
	if len(req.TagIDs) > 0 {
		valid, err := h.tagRepo.ValidateTagIDs(r.Context(), req.TagIDs)
		if err != nil {
			log.Printf("验证标签 ID 失败: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
			return
		}
		if !valid {
			w.WriteHeader(http.StatusBadRequest)
			encodeJSON(w, model.APIResponse{Success: false, Message: "包含无效的标签 ID"})
			return
		}
	}

	if err := h.tagRepo.SetProblemTagsNonTx(r.Context(), problemID, req.TagIDs); err != nil {
		log.Printf("更新题目标签失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	encodeJSON(w, model.APIResponse{Success: true, Message: "更新成功"})
}

// HandleTagStats 处理 GET /api/tags/stats
func (h *TagHandler) HandleTagStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	var several *int
	if s := r.URL.Query().Get("s"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			several = &v
		}
	}

	stats, err := h.tagRepo.GetTagStats(r.Context(), userID, several)
	if err != nil {
		log.Printf("查询知识点统计失败: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}
	if stats == nil {
		stats = []model.TagStats{}
	}
	encodeJSON(w, model.APIResponse{Success: true, Message: "ok", Data: stats})
}
