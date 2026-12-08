package router

import (
	"bokee/internal/network/api"
	"bokee/internal/network/middleware"
	"bokee/pkg/routex"

	"github.com/gin-gonic/gin"
)

var articleCommentApi = api.ArticleCommentApi{}

// InitArticleCommentRouter 评论列表允许游客查看，发表与删除需要登录
func InitArticleCommentRouter(publicGroup, privateGroup *gin.RouterGroup) {
	const module = "文章评论模块"

	articleCommentPublic := routex.NewGroup(module, publicGroup.Group("/article_comment"))
	articleCommentPublic.Use(middleware.OptionalAuthMiddleware())
	{
		articleCommentPublic.POST("/list", "获取评论列表", articleCommentApi.List)
	}

	articleCommentPrivate := routex.NewGroup(module, privateGroup.Group("/article_comment"))
	{
		articleCommentPrivate.POST("/create", "创建评论", articleCommentApi.Create)
		articleCommentPrivate.DELETE("/delete", "删除评论", articleCommentApi.Delete)
		articleCommentPrivate.POST("/like", "点赞评论", articleCommentApi.Like)
	}
}
