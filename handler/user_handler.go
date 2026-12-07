package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"topic_admin/model"
	"topic_admin/repository"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// contextKey 上下文键类型（unexported，防止外部冲突）
type contextKey string

// 导出的上下文键常量，供 auth_middleware 等外部使用
const (
	ContextKeyUserID   contextKey = "userID"
	ContextKeyUsername contextKey = "username"
)

// bcryptCost 密码哈希成本，12 比默认值 10 更安全
const bcryptCost = 12

var emailRegexp = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// UserHandler 用户请求处理器
type UserHandler struct {
	userRepo  repository.UserRepository
	jwtSecret []byte
}

// NewUserHandler 创建用户处理器实例
func NewUserHandler(userRepo repository.UserRepository, jwtSecret string) *UserHandler {
	return &UserHandler{
		userRepo:  userRepo,
		jwtSecret: []byte(jwtSecret),
	}
}

// ValidateRegisterInput 验证注册请求参数
// 用户名长度 3-50 个字符（去除前后空白）、不能全是空白；密码 6-72 字节；邮箱格式校验
func ValidateRegisterInput(req *model.RegisterRequest) error {
	username := strings.TrimSpace(req.Username)
	if username != req.Username {
		return fmt.Errorf("用户名不能包含前后空白字符")
	}
	// 按字符计数，与前端 length 及数据库 VARCHAR(50) 保持一致（中文用户名不再按字节被误拒）
	usernameLen := utf8.RuneCountInString(username)
	if usernameLen < 3 || usernameLen > 50 {
		return fmt.Errorf("用户名长度必须在 3-50 个字符之间")
	}
	if err := validatePassword(req.Password); err != nil {
		return err
	}
	if !ValidateEmail(req.Email) {
		return fmt.Errorf("邮箱格式不正确")
	}
	return nil
}

// bcryptMaxPasswordBytes bcrypt 能处理的最大密码字节数，超过时 GenerateFromPassword 返回 ErrPasswordTooLong
const bcryptMaxPasswordBytes = 72

// validatePassword 校验密码长度：至少 6 个字符，至多 72 字节（bcrypt 限制）
func validatePassword(password string) error {
	if len(password) < 6 {
		return fmt.Errorf("密码长度不能少于 6 个字符")
	}
	if len(password) > bcryptMaxPasswordBytes {
		return fmt.Errorf("密码过长，最多 72 字节（约 72 个英文字符或 24 个汉字）")
	}
	return nil
}

// ValidateEmail 验证邮箱格式
func ValidateEmail(email string) bool {
	return emailRegexp.MatchString(email)
}

// GenerateToken 生成 JWT 令牌，24 小时过期
func GenerateToken(userID int, username string, secret []byte) (string, error) {
	claims := &model.Claims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ParseToken 解析并验证 JWT 令牌
func ParseToken(tokenString string, secret []byte) (*model.Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &model.Claims{}, func(token *jwt.Token) (any, error) {
		// 验证签名方法
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("不支持的签名方法: %v", token.Header["alg"])
		}
		return secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*model.Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("无效的令牌")
	}
	return claims, nil
}

// Register 处理用户注册 POST /api/register
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// HTTP 方法检查：仅允许 POST
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	// 解析请求体
	var req model.RegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "请求参数格式错误"})
		return
	}

	// 输入验证
	if err := ValidateRegisterInput(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: err.Error()})
		return
	}

	// 密码哈希
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcryptCost)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 创建用户
	user := &model.User{
		Username:     req.Username,
		PasswordHash: string(hashedPassword),
		Email:        req.Email,
	}
	created, err := h.userRepo.CreateUser(r.Context(), user)
	if err != nil {
		if errors.Is(err, model.ErrDuplicateUsername) {
			w.WriteHeader(http.StatusConflict)
			encodeJSON(w, model.APIResponse{Success: false, Message: "用户名已存在"})
			return
		}
		if errors.Is(err, model.ErrDuplicateEmail) {
			w.WriteHeader(http.StatusConflict)
			encodeJSON(w, model.APIResponse{Success: false, Message: "邮箱已存在"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 返回 201 和用户信息（不含密码哈希）
	w.WriteHeader(http.StatusCreated)
	encodeJSON(w, model.APIResponse{Success: true, Message: "注册成功", Data: created})
}

// Login 处理用户登录 POST /api/login
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// HTTP 方法检查：仅允许 POST
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	// 解析请求体
	var req model.LoginRequest
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "请求参数格式错误"})
		return
	}

	// 校验非空：空字符串直接返回参数错误，避免无意义查库
	if req.Username == "" || req.Password == "" {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "用户名和密码不能为空"})
		return
	}

	// 查找用户（含密码哈希）
	user, err := h.userRepo.FindByUsername(r.Context(), req.Username)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			// 统一返回"用户名或密码错误"，防止用户名枚举攻击
			w.WriteHeader(http.StatusUnauthorized)
			encodeJSON(w, model.APIResponse{Success: false, Message: "用户名或密码错误"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		// 统一返回"用户名或密码错误"，防止枚举攻击
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "用户名或密码错误"})
		return
	}

	// 生成 JWT 令牌
	token, err := GenerateToken(user.ID, user.Username, h.jwtSecret)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 返回令牌
	encodeJSON(w, model.APIResponse{
		Success: true,
		Message: "登录成功",
		Data:    model.LoginResponse{Token: token},
	})
}

// Profile 获取当前用户信息 GET /api/user/profile
func (h *UserHandler) Profile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// HTTP 方法检查：仅允许 GET
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	// 从 context 获取用户 ID
	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}

	// 查询用户信息（不含密码哈希）
	user, err := h.userRepo.FindByID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			w.WriteHeader(http.StatusNotFound)
			encodeJSON(w, model.APIResponse{Success: false, Message: "用户未找到"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	encodeJSON(w, model.APIResponse{Success: true, Message: "ok", Data: user})
}

// ChangePassword 修改密码 PUT /api/user/password
func (h *UserHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// HTTP 方法检查：仅允许 PUT
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		encodeJSON(w, model.APIResponse{Success: false, Message: "不支持的请求方法"})
		return
	}

	// 从 context 获取用户信息
	userID, ok := r.Context().Value(ContextKeyUserID).(int)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证信息"})
		return
	}
	username, _ := r.Context().Value(ContextKeyUsername).(string)

	// 解析请求体
	var req model.ChangePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "请求参数格式错误"})
		return
	}

	// 查找用户（含密码哈希，用于验证旧密码）
	user, err := h.userRepo.FindByUsername(r.Context(), username)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			w.WriteHeader(http.StatusNotFound)
			encodeJSON(w, model.APIResponse{Success: false, Message: "用户未找到"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: "旧密码错误"})
		return
	}

	// 校验新密码长度
	if err := validatePassword(req.NewPassword); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		encodeJSON(w, model.APIResponse{Success: false, Message: err.Error()})
		return
	}

	// 新密码哈希
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcryptCost)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	// 更新密码
	if err := h.userRepo.UpdatePassword(r.Context(), userID, string(hashedPassword)); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		encodeJSON(w, model.APIResponse{Success: false, Message: "服务器内部错误"})
		return
	}

	encodeJSON(w, model.APIResponse{Success: true, Message: "密码修改成功"})
}

// SetUserContext 将用户信息注入 context（供中间件使用）
func SetUserContext(ctx context.Context, userID int, username string) context.Context {
	ctx = context.WithValue(ctx, ContextKeyUserID, userID)
	ctx = context.WithValue(ctx, ContextKeyUsername, username)
	return ctx
}
