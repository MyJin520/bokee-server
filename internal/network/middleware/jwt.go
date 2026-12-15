package middleware

import (
	"bokee/global"
	"bokee/internal/mods/response"
	"bokee/pkg/jwtx"
	"bokee/pkg/redisx"
	"go.uber.org/zap"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware JWT 认证中间件
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := jwtx.ExtractBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			global.Log.Error("Authorization 头无效", zap.String("header", c.GetHeader("Authorization")), zap.Error(err))
			response.Fail(http.StatusUnauthorized, err.Error(), c)
			c.Abort()
			return
		}

		// 解析并验证 token
		claims, err := jwtx.ParseToken(tokenString)
		if err != nil {
			global.Log.Error("无效的 JWT 令牌", zap.Error(err))
			response.Fail(http.StatusUnauthorized, "无效或过期的认证令牌", c)
			c.Abort()
			return
		}

		// 检查 Redis 黑名单：单 Token 登出 + 用户级失效水位（改密码后旧会话立即作废）
		blocked, err := redisx.IsTokenBlocked(c.Request.Context(), tokenString, claims.UserID, numericDatePtr(claims.IssuedAt))
		if err != nil {
			global.Log.Error("Redis 黑名单查询失败", zap.String("jti", claims.ID), zap.Error(err))
			// 查询失败放行，不阻断请求
		} else if blocked {
			global.Log.Error("Token 已被拉黑", zap.String("jti", claims.ID), zap.Uint("userID", claims.UserID))
			response.Fail(http.StatusUnauthorized, "令牌已失效，请重新登录", c)
			c.Abort()
			return
		}

		// 将用户信息存入 Gin 上下文
		c.Set("userID", claims.UserID)
		c.Set("userName", claims.UserName)
		c.Set("roleCodes", claims.RoleCodes)

		c.Next()
	}
}

// OptionalAuthMiddleware 可选鉴权中间件：携带合法 token 时解析用户信息写入上下文，否则按游客放行。
// 用于「列表类公开接口需要区分登录态」的场景，例如评论列表返回当前用户是否已点赞。
func OptionalAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := jwtx.ExtractBearerToken(c.GetHeader("Authorization"))
		if err != nil {
			c.Next()
			return
		}

		claims, err := jwtx.ParseToken(tokenString)
		if err != nil {
			c.Next()
			return
		}

		blocked, err := redisx.IsTokenBlocked(c.Request.Context(), tokenString, claims.UserID, numericDatePtr(claims.IssuedAt))
		if err == nil && blocked {
			c.Next()
			return
		}

		c.Set("userID", claims.UserID)
		c.Set("userName", claims.UserName)
		c.Set("roleCodes", claims.RoleCodes)
		c.Next()
	}
}

// numericDatePtr 把 JWT 的 NumericDate 转成 *time.Time，供黑名单校验使用（缺失时返回 nil）
func numericDatePtr(n *jwt.NumericDate) *time.Time {
	if n == nil {
		return nil
	}
	t := n.Time
	return &t
}

// GetUserIDFromContext 从上下文获取当前登录用户的 ID
func GetUserIDFromContext(c *gin.Context) (uint, bool) {
	userID, exists := c.Get("userID")
	if !exists {
		return 0, false
	}
	id, ok := userID.(uint)
	return id, ok
}

// GetUsernameFromContext 从上下文获取当前登录用户名
func GetUsernameFromContext(c *gin.Context) (string, bool) {
	username, exists := c.Get("userName")
	if !exists {
		return "", false
	}
	name, ok := username.(string)
	return name, ok
}

// GetRoleCodesFromContext 从上下文获取当前登录用户的角色标识码列表
func GetRoleCodesFromContext(c *gin.Context) ([]uint, bool) {
	roleCodes, exists := c.Get("roleCodes")
	if !exists {
		return nil, false
	}
	codes, ok := roleCodes.([]uint)
	return codes, ok
}
