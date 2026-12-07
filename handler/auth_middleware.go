package handler

import (
	"errors"
	"net/http"
	"strings"

	"topic_admin/model"

	"github.com/golang-jwt/jwt/v5"
)

// AuthMiddleware 创建 JWT 认证中间件
// 从 Authorization 头部提取 Bearer 令牌，验证签名和过期时间，
// 将用户 ID 和用户名注入请求 context
func AuthMiddleware(jwtSecret []byte, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		// 获取 Authorization 头部
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			w.WriteHeader(http.StatusUnauthorized)
			encodeJSON(w, model.APIResponse{Success: false, Message: "缺少认证令牌"})
			return
		}

		// 校验 Bearer 格式
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" || parts[1] == "" {
			w.WriteHeader(http.StatusUnauthorized)
			encodeJSON(w, model.APIResponse{Success: false, Message: "认证令牌格式错误"})
			return
		}
		tokenString := parts[1]

		// 解析并验证令牌
		claims, err := ParseToken(tokenString, jwtSecret)
		if err != nil {
			// 区分令牌过期和其他验证错误
			if errors.Is(err, jwt.ErrTokenExpired) {
				w.WriteHeader(http.StatusUnauthorized)
				encodeJSON(w, model.APIResponse{Success: false, Message: "认证令牌已过期"})
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			encodeJSON(w, model.APIResponse{Success: false, Message: "无效的认证令牌"})
			return
		}

		// 将用户信息注入 context，交给下游处理器
		ctx := SetUserContext(r.Context(), claims.UserID, claims.Username)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
