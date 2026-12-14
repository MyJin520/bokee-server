package router

import (
	"bokee/internal/network/api"
	"bokee/internal/network/middleware"
	"bokee/pkg/routex"

	"github.com/gin-gonic/gin"
)

var articleApi = api.ArticleApi{}

// InitArticleRouter 文章详情/列表允许游客查看，发表/更新/删除需要登录
func InitArticleRouter(publicGroup *gin.RouterGroup, privateGroup *gin.RouterGroup) {
	const module = "文章模块"

	// 挂可选鉴权：游客可访问，登录用户携带 userID，用于私密文章的作者校验
	articlePublic := routex.NewGroup(module, publicGroup.Group("/article"))
	articlePublic.Use(middleware.OptionalAuthMiddleware())
	{
		articlePublic.GET("/get_info", "获取文章详情", articleApi.GetInfo)              // 获取文章详情
		articlePublic.POST("/list", "分页获取文章列表", articleApi.List)                  // 分页获取文章列表
		articlePublic.POST("/list_by_user", "查看指定用户的所有文章", articleApi.ListByUser) // 查看指定用户的所有文章
	}

	articlePrivate := routex.NewGroup(module, privateGroup.Group("/article"))
	{
		articlePrivate.POST("/create", "创建文章", articleApi.Create)              // 创建文章
		articlePrivate.PUT("/update", "更新文章", articleApi.Update)               // 更新文章
		articlePrivate.DELETE("/delete", "删除文章", articleApi.Delete)            // 删除文章
		articlePrivate.POST("/list_by_me", "查询自己的所有私密文章", articleApi.ListByMe) // 查询自己的所有私密文章
	}
}
