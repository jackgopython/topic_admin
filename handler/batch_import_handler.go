package handler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"topic_admin/model"
	"topic_admin/repository"
)

// maxBatchQuestions 单次批量导入的最大题目数，避免超长事务
const maxBatchQuestions = 200

// htmlTagPattern 匹配 HTML 标签（含自闭合标签）
var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// answerPatterns 答案提取正则列表，按优先级匹配
var answerPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?im)(?:^|\r?\n)\s*答案[：:]\s*(.+?)(?:\r?\n|$)`),
	regexp.MustCompile(`(?im)(?:^|\r?\n)\s*答[：:]\s*(.+?)(?:\r?\n|$)`),
	regexp.MustCompile(`(?im)(?:^|\r?\n)\s*Answer[：:]\s*(.+?)(?:\r?\n|$)`),
}

// selfClosingTags 不需要闭合的 HTML 标签
var selfClosingTags = map[string]bool{
	"br": true, "hr": true, "img": true, "input": true,
	"meta": true, "link": true, "area": true, "base": true,
	"col": true, "embed": true, "source": true, "track": true, "wbr": true,
}

// BatchImportHandler 批量导入处理器
type BatchImportHandler struct {
	repo    repository.SubjectTopicRepository
	tagRepo repository.TagRepository
}

// NewBatchImportHandler 创建批量导入处理器实例
func NewBatchImportHandler(repo repository.SubjectTopicRepository, tagRepo repository.TagRepository) *BatchImportHandler {
	return &BatchImportHandler{repo: repo, tagRepo: tagRepo}
}

// Preview 处理批量导入预览请求
// POST /api/batch-import/preview
// 拆分 HTML 内容并返回预览结果，不写入数据库
func (h *BatchImportHandler) Preview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondJSON(w, http.StatusMethodNotAllowed, model.APIResponse{
			Success: false, Message: "仅支持 POST 请求",
		})
		return
	}

	var req model.BatchImportPreviewRequest
	if err := decodeJSONWithLimit(r, &req, maxRichContentBodySize); err != nil {
		if isBodyTooLarge(err) {
			respondJSON(w, http.StatusRequestEntityTooLarge, model.APIResponse{
				Success: false, Message: "导入内容过大，请分批导入",
			})
			return
		}
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "请求参数格式错误",
		})
		return
	}

	if strings.TrimSpace(req.Content) == "" {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "题目内容不能为空",
		})
		return
	}

	if strings.TrimSpace(req.Delimiter) == "" {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "分隔符不能为空",
		})
		return
	}

	req.Several = clampSeveral(req.Several)

	questions, splitErrors := splitHTMLByDelimiter(req.Content, req.Delimiter, req.Several)
	if len(questions) > maxBatchQuestions {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: fmt.Sprintf("单次最多导入 %d 题，当前解析出 %d 题，请分批导入", maxBatchQuestions, len(questions)),
		})
		return
	}
	if len(questions) == 0 {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: fmt.Sprintf("未能从内容中解析出任何题目%s", joinErrors(splitErrors)),
			Data: splitErrors,
		})
		return
	}

	respondJSON(w, http.StatusOK, model.APIResponse{
		Success: true,
		Message: fmt.Sprintf("成功解析 %d 道题目", len(questions)),
		Data: map[string]any{
			"questions":    questions,
			"split_errors": splitErrors,
			"total":        len(questions),
		},
	})
}

// Confirm 处理批量导入确认请求
// POST /api/batch-import/confirm
// 用户确认预览结果后，将题目逐条写入数据库
func (h *BatchImportHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondJSON(w, http.StatusMethodNotAllowed, model.APIResponse{
			Success: false, Message: "仅支持 POST 请求",
		})
		return
	}

	var req model.BatchImportConfirmRequest
	if err := decodeJSONWithLimit(r, &req, maxRichContentBodySize); err != nil {
		if isBodyTooLarge(err) {
			respondJSON(w, http.StatusRequestEntityTooLarge, model.APIResponse{
				Success: false, Message: "导入内容过大，请分批导入",
			})
			return
		}
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "请求参数格式错误",
		})
		return
	}

	if len(req.Questions) == 0 {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: "题目列表不能为空",
		})
		return
	}

	if len(req.Questions) > maxBatchQuestions {
		respondJSON(w, http.StatusBadRequest, model.APIResponse{
			Success: false, Message: fmt.Sprintf("单次最多导入 %d 题，请分批导入", maxBatchQuestions),
		})
		return
	}

	req.Several = clampSeveral(req.Several)

	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		respondJSON(w, http.StatusUnauthorized, model.APIResponse{
			Success: false, Message: "未认证，无法导入题目",
		})
		return
	}

	tagIDs := req.TagIDs
	if len(tagIDs) > 0 && h.tagRepo != nil {
		valid, err := h.tagRepo.ValidateTagIDs(r.Context(), tagIDs)
		if err != nil || !valid {
			if err != nil {
				log.Printf("批量导入：验证标签 ID 失败: %v", err)
			}
			respondJSON(w, http.StatusBadRequest, model.APIResponse{
				Success: false, Message: "标签 ID 无效，请检查后重试",
			})
			return
		}
	}

	response := h.importQuestions(r.Context(), req.Questions, userID, tagIDs)

	statusCode := http.StatusOK
	if response.Failed > 0 && response.Succeeded == 0 {
		statusCode = http.StatusBadRequest
	}

	respondJSON(w, statusCode, model.APIResponse{
		Success: response.Failed == 0,
		Message: fmt.Sprintf("批量导入完成：成功 %d 题，失败 %d 题，跳过 %d 题", response.Succeeded, response.Failed, response.Skipped),
		Data:    response,
	})
}

// splitHTMLByDelimiter 在 HTML 内容中安全地按分隔符拆分题目
// 只在 HTML 标签外部匹配分隔符，拆分后自动补全未闭合的标签
func splitHTMLByDelimiter(content, delimiter string, defaultSeveral int) ([]model.ParsedQuestion, []string) {
	content = normalizeLineEndings(content)

	splitPositions := findSafeSplitPositions(content, delimiter)
	if len(splitPositions) == 0 {
		plainText := stripHTMLTags(content)
		if strings.TrimSpace(plainText) == "" {
			return nil, []string{"内容为空或仅包含 HTML 标签"}
		}
		return []model.ParsedQuestion{{
			Index:            1,
			ExerciseProblems: strings.TrimSpace(content),
			Several:          defaultSeveral,
		}}, nil
	}

	var segments []string
	prev := 0
	for _, pos := range splitPositions {
		seg := content[prev:pos]
		segments = append(segments, seg)
		prev = pos + len(delimiter)
	}
	if prev < len(content) {
		segments = append(segments, content[prev:])
	}

	var questions []model.ParsedQuestion
	var errors []string
	idx := 1

	for _, seg := range segments {
		balanced := balanceHTMLTags(seg)
		balanced = strings.TrimSpace(balanced)

		plainText := stripHTMLTags(balanced)
		if strings.TrimSpace(plainText) == "" {
			errors = append(errors, fmt.Sprintf("第 %d 题内容为空，已跳过", idx))
			idx++
			continue
		}

		problems, answer := extractAnswerFromHTML(balanced)

		questions = append(questions, model.ParsedQuestion{
			Index:            idx,
			ExerciseProblems: problems,
			Answer:           answer,
			Several:          defaultSeveral,
		})
		idx++
	}

	return questions, errors
}

// findSafeSplitPositions 在 HTML 内容中查找分隔符位置，仅返回标签外部的位置
// 避免在 <img src="---"> 等标签属性内部错误拆分
// 当分隔符本身是 HTML 标签/注释格式（如 <!-- 第1题 -->、<hr>）时，直接全文搜索匹配
func findSafeSplitPositions(content, delimiter string) []int {
	var positions []int

	if isHTMLLikeDelimiter(delimiter) {
		searchStart := 0
		for {
			idx := strings.Index(content[searchStart:], delimiter)
			if idx == -1 {
				break
			}
			positions = append(positions, searchStart+idx)
			searchStart = searchStart + idx + len(delimiter)
		}
		return positions
	}

	tagRanges := findHTMLTagRanges(content)

	searchStart := 0
	for {
		idx := strings.Index(content[searchStart:], delimiter)
		if idx == -1 {
			break
		}
		absPos := searchStart + idx

		if !isInsideTagRange(absPos, len(delimiter), tagRanges) {
			positions = append(positions, absPos)
		}

		searchStart = absPos + len(delimiter)
	}

	return positions
}

// isHTMLLikeDelimiter 判断分隔符是否为 HTML 标签或注释格式
func isHTMLLikeDelimiter(delimiter string) bool {
	trimmed := strings.TrimSpace(delimiter)
	return strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">")
}

// findHTMLTagRanges 查找所有 HTML 标签的起止位置
func findHTMLTagRanges(content string) [][2]int {
	var ranges [][2]int
	locs := htmlTagPattern.FindAllStringIndex(content, -1)
	for _, loc := range locs {
		ranges = append(ranges, [2]int{loc[0], loc[1]})
	}
	return ranges
}

// isInsideTagRange 检查给定范围是否与任何 HTML 标签范围重叠
func isInsideTagRange(start, length int, tagRanges [][2]int) bool {
	end := start + length
	for _, r := range tagRanges {
		if start < r[1] && end > r[0] {
			return true
		}
	}
	return false
}

// balanceHTMLTags 补全 HTML 片段中未闭合的标签
func balanceHTMLTags(html string) string {
	var openStack []string

	locs := htmlTagPattern.FindAllStringSubmatchIndex(html, -1)
	for _, loc := range locs {
		fullMatch := html[loc[0]:loc[1]]
		if strings.HasPrefix(fullMatch, "</") {
			tagName := extractTagName(fullMatch[2:])
			if tagName != "" && !selfClosingTags[tagName] {
				if len(openStack) > 0 && openStack[len(openStack)-1] == tagName {
					openStack = openStack[:len(openStack)-1]
				}
			}
		} else if strings.HasPrefix(fullMatch, "<") && !strings.HasPrefix(fullMatch, "<!") {
			tagName := extractTagName(fullMatch[1:])
			if tagName != "" && !selfClosingTags[tagName] && !strings.HasSuffix(fullMatch, "/>") {
				openStack = append(openStack, tagName)
			}
		}
	}

	if len(openStack) == 0 {
		return html
	}

	var closing strings.Builder
	for i := len(openStack) - 1; i >= 0; i-- {
		closing.WriteString("</")
		closing.WriteString(openStack[i])
		closing.WriteString(">")
	}

	return html + closing.String()
}

// extractTagName 从标签内容中提取标签名
func extractTagName(s string) string {
	var name strings.Builder
	for _, ch := range s {
		if ch == '>' || ch == ' ' || ch == '/' || ch == '\t' || ch == '\n' || ch == '\r' {
			break
		}
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			name.WriteRune(ch)
		}
	}
	return strings.ToLower(name.String())
}

// extractAnswerFromHTML 从 HTML 题目中提取答案
func extractAnswerFromHTML(html string) (string, *string) {
	plainText := stripHTMLTags(html)
	for _, pattern := range answerPatterns {
		loc := pattern.FindStringSubmatchIndex(plainText)
		if loc != nil {
			answerText := strings.TrimSpace(plainText[loc[2]:loc[3]])
			if answerText == "" {
				continue
			}

			answerPrefix := plainText[loc[0]:loc[2]]
			answerSuffix := plainText[loc[1]:]

			htmlBefore := removeAnswerFromHTML(html, answerPrefix, answerText, answerSuffix)
			answerHTML := "<div>" + answerText + "</div>"

			return strings.TrimSpace(htmlBefore), &answerHTML
		}
	}
	return html, nil
}

// removeAnswerFromHTML 从 HTML 中移除答案部分
func removeAnswerFromHTML(html, answerPrefix, answerText, answerSuffix string) string {
	plainText := stripHTMLTags(html)
	answerFull := answerPrefix + answerText + answerSuffix

	idx := strings.Index(plainText, answerFull)
	if idx == -1 {
		return html
	}

	plainBefore := plainText[:idx]
	plainAfter := plainText[idx+len(answerFull):]

	htmlBefore := mapPlainTextToHTML(html, plainBefore)
	htmlAfter := mapPlainTextToHTMLFromEnd(html, plainAfter)

	result := htmlBefore + htmlAfter
	return strings.TrimSpace(result)
}

// mapPlainTextToHTML 将纯文本前缀映射回 HTML，保留标签
func mapPlainTextToHTML(html, plainPrefix string) string {
	plainIdx := 0
	result := strings.Builder{}
	for i := 0; i < len(html) && plainIdx < len(plainPrefix); i++ {
		if html[i] == '<' {
			end := strings.Index(html[i:], ">")
			if end == -1 {
				result.WriteString(html[i:])
				break
			}
			result.WriteString(html[i : i+end+1])
			i += end
			continue
		}
		if html[i] == plainPrefix[plainIdx] {
			plainIdx++
		}
		result.WriteByte(html[i])
	}
	return result.String()
}

// mapPlainTextToHTMLFromEnd 将纯文本后缀从 HTML 末尾映射回来
func mapPlainTextToHTMLFromEnd(html, plainSuffix string) string {
	if plainSuffix == "" {
		return ""
	}

	plainRunes := []rune(plainSuffix)
	plainIdx := len(plainRunes) - 1

	htmlRunes := []rune(html)
	resultStart := len(htmlRunes)

	inTag := false
	for i := len(htmlRunes) - 1; i >= 0 && plainIdx >= 0; i-- {
		if htmlRunes[i] == '>' {
			inTag = true
			continue
		}
		if htmlRunes[i] == '<' {
			inTag = false
			continue
		}
		if inTag {
			continue
		}
		if htmlRunes[i] == plainRunes[plainIdx] {
			plainIdx--
			resultStart = i
		}
	}

	if plainIdx >= 0 {
		return html
	}
	return string(htmlRunes[resultStart:])
}

// stripHTMLTags 去除 HTML 标签，返回纯文本
func stripHTMLTags(html string) string {
	return htmlTagPattern.ReplaceAllString(html, "")
}

// normalizeLineEndings 将 Windows 风格换行符统一为 Unix 风格
func normalizeLineEndings(content string) string {
	return strings.ReplaceAll(content, "\r\n", "\n")
}

// importQuestions 在事务中批量导入题目，返回详细的导入结果
func (h *BatchImportHandler) importQuestions(
	ctx context.Context,
	questions []model.BatchImportQuestion,
	userID int,
	tagIDs []int,
) *model.BatchImportResponse {
	response := &model.BatchImportResponse{
		Total:   len(questions),
		Results: make([]model.QuestionImportResult, 0, len(questions)),
	}

	tx, err := h.repo.BeginTx(ctx)
	if err != nil {
		log.Printf("批量导入：开启事务失败: %v", err)
		for _, q := range questions {
			response.Results = append(response.Results, model.QuestionImportResult{
				Index:   q.Index,
				Success: false,
				Error:   "服务器内部错误",
				Content: truncateContent(q.ExerciseProblems),
			})
		}
		response.Failed = len(questions)
		return response
	}

	committed := false
	defer func() {
		if !committed {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				log.Printf("批量导入：事务回滚失败: %v", rbErr)
			}
		}
	}()

	for i, q := range questions {
		if q.Skip {
			response.Results = append(response.Results, model.QuestionImportResult{
				Index: q.Index,
				Skip:  true,
			})
			response.Skipped++
			continue
		}

		plainText := stripHTMLTags(q.ExerciseProblems)
		if strings.TrimSpace(plainText) == "" {
			response.Results = append(response.Results, model.QuestionImportResult{
				Index:   q.Index,
				Success: false,
				Error:   "题目内容不能为空",
			})
			response.Failed++
			continue
		}

		several := clampSeveral(q.Several)

		topic := &model.SubjectTopic{
			ExerciseProblems: q.ExerciseProblems,
			Answer:           q.Answer,
			Several:          several,
			Right:            0,
			UserID:           userID,
		}

		// 注：每题包一层 SAVEPOINT。PostgreSQL 中任一语句出错都会让整个事务进入 aborted 状态，
		// 后续语句全部失败；回滚到保存点可以只丢弃当前题，保证"逐条成功/失败"语义成立（有意为之）
		if _, err := tx.ExecContext(ctx, "SAVEPOINT batch_item"); err != nil {
			log.Printf("批量导入：第 %d 题创建保存点失败: %v", q.Index, err)
			abortRemaining(response, questions[i:], "服务器内部错误")
			return response
		}

		newID, errMsg := h.insertQuestion(ctx, tx, topic, q.Index, tagIDs)
		if errMsg != "" {
			if _, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT batch_item"); err != nil {
				log.Printf("批量导入：第 %d 题回滚到保存点失败: %v", q.Index, err)
				abortRemaining(response, questions[i:], "服务器内部错误")
				return response
			}
			response.Results = append(response.Results, model.QuestionImportResult{
				Index:   q.Index,
				Success: false,
				Error:   errMsg,
				Content: truncateContent(q.ExerciseProblems),
			})
			response.Failed++
			continue
		}

		if _, err := tx.ExecContext(ctx, "RELEASE SAVEPOINT batch_item"); err != nil {
			log.Printf("批量导入：第 %d 题释放保存点失败: %v", q.Index, err)
			abortRemaining(response, questions[i:], "服务器内部错误")
			return response
		}

		response.Results = append(response.Results, model.QuestionImportResult{
			Index:   q.Index,
			Success: true,
			ID:      newID,
		})
		response.Succeeded++
	}

	if response.Succeeded > 0 {
		if err := tx.Commit(); err != nil {
			log.Printf("批量导入：事务提交失败: %v", err)
			markSucceededAsFailed(response, "事务提交失败，所有题目未入库")
		} else {
			committed = true
		}
	}

	return response
}

// insertQuestion 在事务中插入单题并关联标签，失败时返回面向用户的错误描述
func (h *BatchImportHandler) insertQuestion(
	ctx context.Context,
	tx *sql.Tx,
	topic *model.SubjectTopic,
	index int,
	tagIDs []int,
) (int, string) {
	newID, err := h.repo.InsertWithTx(ctx, tx, topic)
	if err != nil {
		// 注：DB 错误细节只写日志，不暴露给前端（有意为之，避免泄漏内部结构）
		log.Printf("批量导入：第 %d 题插入失败: %v", index, err)
		return 0, "数据库插入失败"
	}
	if len(tagIDs) > 0 && h.tagRepo != nil {
		if err := h.tagRepo.SetProblemTags(ctx, tx, newID, tagIDs); err != nil {
			log.Printf("批量导入：第 %d 题标签关联失败: %v", index, err)
			return 0, "标签关联失败"
		}
	}
	return newID, ""
}

// abortRemaining 事务不可用时终止导入：剩余题目记为失败，已成功的也因事务回滚而失败
func abortRemaining(response *model.BatchImportResponse, remaining []model.BatchImportQuestion, errMsg string) {
	for _, q := range remaining {
		if q.Skip {
			response.Results = append(response.Results, model.QuestionImportResult{Index: q.Index, Skip: true})
			response.Skipped++
			continue
		}
		response.Results = append(response.Results, model.QuestionImportResult{
			Index:   q.Index,
			Success: false,
			Error:   errMsg,
			Content: truncateContent(q.ExerciseProblems),
		})
		response.Failed++
	}
	markSucceededAsFailed(response, "事务中断，所有题目未入库")
}

// markSucceededAsFailed 事务未提交时，把已标记成功的题目改为失败
func markSucceededAsFailed(response *model.BatchImportResponse, errMsg string) {
	for i := range response.Results {
		if response.Results[i].Success {
			response.Results[i].Success = false
			response.Results[i].ID = 0
			response.Results[i].Error = errMsg
			response.Succeeded--
			response.Failed++
		}
	}
}

// truncateContent 截断题目内容用于错误提示，最多保留 50 个字符
func truncateContent(content string) string {
	plain := stripHTMLTags(content)
	oneLine := strings.ReplaceAll(plain, "\n", " ")
	oneLine = strings.TrimSpace(oneLine)
	runes := []rune(oneLine)
	if len(runes) > 50 {
		return string(runes[:50]) + "..."
	}
	return oneLine
}

// joinErrors 将错误信息列表拼接为可读字符串
func joinErrors(errs []string) string {
	if len(errs) == 0 {
		return ""
	}
	return "（" + strings.Join(errs, "；") + "）"
}
