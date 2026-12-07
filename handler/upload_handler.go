package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"topic_admin/model"
	"topic_admin/repository"
)

// UploadHandler 处理单题 HTML 入库请求（手动输入模式使用）
type UploadHandler struct {
	repo    repository.SubjectTopicRepository
	tagRepo repository.TagRepository
}

// NewUploadHandler 创建 UploadHandler 实例
func NewUploadHandler(repo repository.SubjectTopicRepository, tagRepo repository.TagRepository) *UploadHandler {
	return &UploadHandler{
		repo:    repo,
		tagRepo: tagRepo,
	}
}

// confirmRequest 确认入库请求体
type confirmRequest struct {
	HTML    string `json:"html"`
	Several int    `json:"several"`
	TagIDs  []int  `json:"tag_ids"` // 关联的标签 ID 列表
}

// Confirm 用户确认识别结果后写入数据库
func (h *UploadHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondJSON(w, http.StatusMethodNotAllowed, model.APIResponse{
			Success: false, Message: "仅支持 POST 请求",
		})
		return
	}

	var req confirmRequest
	if err := decodeJSONWithLimit(r, &req, maxRichContentBodySize); err != nil {
		if isBodyTooLarge(err) {
			respondJSON(w, http.StatusRequestEntityTooLarge, model.APIResponse{
				Success: false, Message: "题目内容过大",
			})
			return
		}
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "请求参数格式错误",
		})
		return
	}

	if strings.TrimSpace(req.HTML) == "" {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "题目内容不能为空",
		})
		return
	}

	req.Several = clampSeveral(req.Several)

	// 从认证 context 提取当前用户 ID
	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		respondJSON(w, http.StatusUnauthorized, model.APIResponse{
			Success: false, Message: "未认证，无法入库题目",
		})
		return
	}

	topic := &model.SubjectTopic{
		ExerciseProblems: req.HTML,
		Several:          req.Several,
		Right:            0,
		UserID:           userID,
	}

	ctx := r.Context()

	// 开启事务
	tx, err := h.repo.BeginTx(ctx)
	if err != nil {
		log.Printf("开启事务失败: %v", err)
		respondJSON(w, http.StatusInternalServerError, model.APIResponse{
			Success: false, Message: "保存题目失败",
		})
		return
	}

	committed := false
	defer func() {
		if !committed {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				log.Printf("事务回滚失败: %v", rbErr)
			}
		}
	}()

	// 在事务中插入题目
	newID, err := h.repo.InsertWithTx(ctx, tx, topic)
	if err != nil {
		log.Printf("插入题目失败: %v", err)
		respondJSON(w, http.StatusInternalServerError, model.APIResponse{
			Success: false, Message: "保存题目失败",
		})
		return
	}

	// 关联标签
	if len(req.TagIDs) > 0 && h.tagRepo != nil {
		// 验证标签 ID 有效性
		valid, err := h.tagRepo.ValidateTagIDs(ctx, req.TagIDs)
		if err != nil || !valid {
			if err != nil {
				log.Printf("验证标签 ID 失败: %v", err)
			}
			respondJSON(w, http.StatusBadRequest, model.APIResponse{
				Success: false, Message: "标签 ID 无效，题目未入库",
			})
			return
		}

		if err := h.tagRepo.SetProblemTags(ctx, tx, newID, req.TagIDs); err != nil {
			log.Printf("关联标签失败: %v", err)
			respondJSON(w, http.StatusInternalServerError, model.APIResponse{
				Success: false, Message: "标签关联失败，题目未入库",
			})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Printf("事务提交失败: %v", err)
		respondJSON(w, http.StatusInternalServerError, model.APIResponse{
			Success: false, Message: "保存题目失败",
		})
		return
	}
	committed = true

	respondJSON(w, http.StatusOK, model.APIResponse{
		Success: true, Message: "题目已入库",
	})
}

// respondJSON 以 JSON 格式写入 HTTP 响应
func respondJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("写 JSON 响应失败: %v", err)
	}
}
