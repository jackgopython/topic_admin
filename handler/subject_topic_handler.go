package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"topic_admin/model"
	"topic_admin/repository"
)

// SubjectTopicHandler 题目处理器
type SubjectTopicHandler struct {
	repo    repository.SubjectTopicRepository
	tagRepo repository.TagRepository
}

// NewSubjectTopicHandler 创建题目处理器实例
func NewSubjectTopicHandler(repo repository.SubjectTopicRepository, tagRepo repository.TagRepository) *SubjectTopicHandler {
	return &SubjectTopicHandler{repo: repo, tagRepo: tagRepo}
}

// parseQueryParams 解析查询参数
// 注：不再从 URL 读取 user_id，user_id 由认证 context 强制注入（有意为之，防止
// 越权查询其他用户的题目）
func (h *SubjectTopicHandler) parseQueryParams(values url.Values) *model.QueryParams {
	params := &model.QueryParams{}

	if several := values.Get("s"); several != "" {
		if v, err := strconv.Atoi(several); err == nil {
			params.Several = &v
		}
	}

	if right := values.Get("r"); right != "" {
		if v, err := strconv.Atoi(right); err == nil {
			params.Right = &v
		}
	}

	if tag := values.Get("tag"); tag != "" {
		if v, err := strconv.Atoi(tag); err == nil {
			params.TagID = &v
		}
	}

	// 日期只接受 YYYY-MM-DD，非法值忽略（与其他参数解析失败时的处理一致），避免数据库报错变成 500
	if startDate := values.Get("start_date"); isValidDate(startDate) {
		params.StartDate = startDate
	}
	if endDate := values.Get("end_date"); isValidDate(endDate) {
		params.EndDate = endDate
	}

	if q := strings.TrimSpace(values.Get("q")); q != "" {
		params.Keyword = &q
	}

	// 分页参数：page 从 1 开始，page_size 缺省由调用方决定
	if page := values.Get("page"); page != "" {
		if v, err := strconv.Atoi(page); err == nil && v > 0 {
			params.Page = v
		}
	}
	if pageSize := values.Get("page_size"); pageSize != "" {
		if v, err := strconv.Atoi(pageSize); err == nil && v > 0 {
			params.PageSize = v
		}
	}

	return params
}

// defaultPageSize 题目列表默认每页条数
const defaultPageSize = 10

// maxPageSize 单页最大条数，避免一次拉取过多数据
const maxPageSize = 100

// ProblemsJSON 处理题目查询请求，返回 JSON 格式
func (h *SubjectTopicHandler) ProblemsJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "请求参数错误"})
		return
	}

	params := h.parseQueryParams(values)

	// 强制按当前认证用户过滤，防止越权
	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}
	params.UserID = &userID

	// 应用分页默认值与上限
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize <= 0 {
		params.PageSize = defaultPageSize
	}
	if params.PageSize > maxPageSize {
		params.PageSize = maxPageSize
	}

	// 先统计总数，用于前端分页控件
	total, err := h.repo.Count(r.Context(), params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		log.Printf("统计题目总数失败: %v", err)
		return
	}

	topics, err := h.repo.FindAll(r.Context(), params)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		log.Printf("查询题目列表失败: %v", err)
		return
	}

	// 确保返回空数组而非 null
	if topics == nil {
		topics = []model.SubjectTopic{}
	}

	// 批量获取所有题目的标签
	if h.tagRepo != nil && len(topics) > 0 {
		problemIDs := make([]int, len(topics))
		for i, t := range topics {
			problemIDs[i] = t.ID
		}
		tagsMap, err := h.tagRepo.GetProblemTagsBatch(r.Context(), problemIDs)
		if err != nil {
			log.Printf("批量加载题目标签失败: %v", err)
		} else {
			for i := range topics {
				if tags, ok := tagsMap[topics[i].ID]; ok {
					topics[i].Tags = tags
				}
			}
		}
	}

	paged := model.PagedTopics{
		Items:    topics,
		Total:    total,
		Page:     params.Page,
		PageSize: params.PageSize,
	}

	if err := writeJSON(w, model.APIResponse{Success: true, Message: "ok", Data: paged}); err != nil {
		log.Printf("JSON 编码失败: %v", err)
	}
}

// BatchUpdateRight 批量修改题目做对/做错状态
// PUT /api/problems/batch/right，请求体 {"ids":[1,2,3],"right":1}
func (h *SubjectTopicHandler) BatchUpdateRight(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	var body struct {
		IDs   []int `json:"ids"`
		Right int   `json:"right"`
	}
	if err := decodeJSON(r, &body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "请求体解析失败"})
		return
	}
	if body.Right != 0 && body.Right != 1 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "right 值必须为 0 或 1"})
		return
	}

	// 去重并过滤非法 ID，避免无效参数打到数据库
	idSet := make(map[int]struct{}, len(body.IDs))
	ids := make([]int, 0, len(body.IDs))
	for _, id := range body.IDs {
		if id <= 0 {
			continue
		}
		if _, exists := idSet[id]; exists {
			continue
		}
		idSet[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "请提供有效的题目 ID 列表"})
		return
	}

	updated, err := h.repo.UpdateRightBatch(r.Context(), ids, body.Right, userID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, model.APIResponse{Success: false, Message: "批量更新失败"})
		log.Printf("批量更新题目状态失败: %v", err)
		return
	}

	// 计算无效 ID：请求中存在但未被更新的，即不存在或不属于当前用户
	updatedSet := make(map[int]struct{}, len(updated))
	for _, id := range updated {
		updatedSet[id] = struct{}{}
	}
	invalid := make([]int, 0)
	for _, id := range ids {
		if _, ok := updatedSet[id]; !ok {
			invalid = append(invalid, id)
		}
	}

	if len(invalid) > 0 {
		invalidStrs := make([]string, len(invalid))
		for i, id := range invalid {
			invalidStrs[i] = strconv.Itoa(id)
		}
		// 部分成功仍记成功（success=true），全部失败记 success=false
		writeJSON(w, model.APIResponse{
			Success: len(updated) > 0,
			Message: fmt.Sprintf("成功更新 %d 道题目；以下题目不存在或不属于你：%s", len(updated), strings.Join(invalidStrs, "、")),
			Data:    map[string]any{"affected": len(updated), "invalid_ids": invalid},
		})
		return
	}

	writeJSON(w, model.APIResponse{
		Success: true,
		Message: fmt.Sprintf("成功更新 %d 道题目", len(updated)),
		Data:    map[string]any{"affected": len(updated), "invalid_ids": invalid},
	})
}

// HandleProblem 路由分发：DELETE /api/problems/{id} 和 PUT /api/problems/{id}/{action}
func (h *SubjectTopicHandler) HandleProblem(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// 从认证 context 提取当前用户
	currentUserID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	// 解析路径，格式：/api/problems/{id} 或 /api/problems/{id}/{action}
	const prefix = "/api/problems/"
	path := r.URL.Path
	if len(path) <= len(prefix) {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "缺少题目 ID"})
		return
	}
	rest := path[len(prefix):]

	// 判断是否有子动作后缀
	var idStr, action string
	if idx := strings.Index(rest, "/"); idx >= 0 {
		idStr = rest[:idx]
		action = rest[idx+1:]
	} else {
		idStr = rest
		action = ""
	}

	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, model.APIResponse{Success: false, Message: "无效的题目 ID"})
		return
	}

	// 校验题目归属：未找到返回 404，归属他人返回 403
	if status, msg := h.assertOwner(r, id, currentUserID); status != 0 {
		w.WriteHeader(status)
		writeJSON(w, model.APIResponse{Success: false, Message: msg})
		return
	}

	switch {
	case r.Method == http.MethodPut && action == "":
		// PUT /api/problems/{id} — 更新题目内容
		var body struct {
			ExerciseProblems string `json:"exercise_problems"`
		}
		// 题目内容可能内嵌 Base64 图片，使用富文本上限
		err := decodeJSONWithLimit(r, &body, maxRichContentBodySize)
		if isBodyTooLarge(err) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			writeJSON(w, model.APIResponse{Success: false, Message: "题目内容过大"})
			return
		}
		if err != nil || body.ExerciseProblems == "" {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, model.APIResponse{Success: false, Message: "请求体解析失败或内容为空"})
			return
		}
		if err := h.repo.UpdateExerciseProblems(r.Context(), id, body.ExerciseProblems); err != nil {
			h.respondRepoError(w, err, "更新失败")
			return
		}
		writeJSON(w, model.APIResponse{Success: true, Message: "更新成功"})

	case r.Method == http.MethodDelete && action == "":
		if err := h.repo.Delete(r.Context(), id); err != nil {
			h.respondRepoError(w, err, "删除失败")
			return
		}
		writeJSON(w, model.APIResponse{Success: true, Message: "删除成功"})

	case r.Method == http.MethodPut && action == "right":
		var body struct {
			Right int `json:"right"`
		}
		if err := decodeJSON(r, &body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, model.APIResponse{Success: false, Message: "请求体解析失败"})
			return
		}
		if body.Right != 0 && body.Right != 1 {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, model.APIResponse{Success: false, Message: "right 值必须为 0 或 1"})
			return
		}
		if err := h.repo.UpdateRight(r.Context(), id, body.Right); err != nil {
			h.respondRepoError(w, err, "更新失败")
			return
		}
		writeJSON(w, model.APIResponse{Success: true, Message: "更新成功"})

	case r.Method == http.MethodPut && action == "answer":
		var body struct {
			Answer string `json:"answer"`
		}
		if err := decodeJSONWithLimit(r, &body, maxRichContentBodySize); err != nil {
			if isBodyTooLarge(err) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				writeJSON(w, model.APIResponse{Success: false, Message: "答案内容过大"})
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, model.APIResponse{Success: false, Message: "请求体解析失败"})
			return
		}
		if err := h.repo.UpdateAnswer(r.Context(), id, body.Answer); err != nil {
			h.respondRepoError(w, err, "更新答案失败")
			return
		}
		writeJSON(w, model.APIResponse{Success: true, Message: "答案更新成功"})

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		writeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法或路径"})
	}
}

// assertOwner 校验题目存在且归属当前用户。匹配返回 (0, "")，不匹配返回 HTTP 状态码和提示
func (h *SubjectTopicHandler) assertOwner(r *http.Request, topicID, userID int) (int, string) {
	topic, err := h.repo.FindByID(r.Context(), topicID)
	if err != nil {
		if errors.Is(err, model.ErrTopicNotFound) {
			return http.StatusNotFound, "题目不存在"
		}
		log.Printf("查询题目失败: %v", err)
		return http.StatusInternalServerError, "服务器内部错误"
	}
	if topic.UserID != userID {
		// 注：返回 404 而非 403，避免向越权探测者泄漏题目存在性（有意为之）
		return http.StatusNotFound, "题目不存在"
	}
	return 0, ""
}

// respondRepoError 把 repository 错误统一翻译成 HTTP 响应
func (h *SubjectTopicHandler) respondRepoError(w http.ResponseWriter, err error, fallbackMsg string) {
	if errors.Is(err, model.ErrTopicNotFound) {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, model.APIResponse{Success: false, Message: "题目不存在"})
		return
	}
	log.Printf("repository 错误: %v", err)
	w.WriteHeader(http.StatusInternalServerError)
	writeJSON(w, model.APIResponse{Success: false, Message: fallbackMsg})
}

// writeJSON 将 v 序列化为 JSON 写入 w
func writeJSON(w http.ResponseWriter, v any) error {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("JSON 编码失败: %v", err)
		return err
	}
	return nil
}

// encodeJSON 兼容旧调用名（保持原 API 不变）
func encodeJSON(w http.ResponseWriter, v any) error {
	return writeJSON(w, v)
}

// maxJSONBodySize 普通 JSON 请求体上限
const maxJSONBodySize = 1 << 20 // 1MB

// maxRichContentBodySize 含题目富文本的请求体上限
// 注：上传流程入库的题目 HTML 内嵌 Base64 图片（10MB 原图编码后约 13MB+），1MB 远远不够
const maxRichContentBodySize = 32 << 20 // 32MB

// decodeJSON 从请求体解析 JSON 到 v，限制请求体最大 1MB
func decodeJSON(r *http.Request, v any) error {
	return decodeJSONWithLimit(r, v, maxJSONBodySize)
}

// decodeJSONWithLimit 从请求体解析 JSON 到 v，超过 limit 字节时返回 *http.MaxBytesError
func decodeJSONWithLimit(r *http.Request, v any, limit int64) error {
	// 注：ResponseWriter 传 nil 是安全的，仅少了"超限后关闭连接"的优化（有意为之，保持调用签名简单）
	reader := http.MaxBytesReader(nil, r.Body, limit)
	return json.NewDecoder(reader).Decode(v)
}

// isBodyTooLarge 判断解码错误是否由请求体超限引起
func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// isValidDate 判断字符串是否为合法的 YYYY-MM-DD 日期
func isValidDate(s string) bool {
	if s == "" {
		return false
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// clampSeveral 把题目年级值收敛到 [1, 12] 范围内，越界统一回退为 1
// 提取为公共函数以避免 Confirm 和 BatchImport 处出现校验分歧
func clampSeveral(v int) int {
	if v < 1 || v > 12 {
		return 1
	}
	return v
}
