package api

import (
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"bokee/internal/network/middleware"
	"bokee/internal/network/service"
	"bokee/pkg/routex"

	"github.com/gin-gonic/gin"
)

type ArticleCommentApi struct{}

var articleCommentService = &service.ArticleCommentService{}

func (a *ArticleCommentApi) Create(c *gin.Context) {
	var req request.CreateArticleCommentReq
	if err := routex.BindCheckStruct(c, &req); err != nil {
		response.FailWithRequest(err.Error(), c)
		return
	}
	userID, _ := middleware.GetUserIDFromContext(c)
	resp, err := articleCommentService.Create(c.Request.Context(), req, userID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(resp, "评论成功", c)
}

func (a *ArticleCommentApi) Delete(c *gin.Context) {
	commentID, err := routex.QueryUint(c, "id")
	if err != nil {
		response.FailWithRequest(err.Error(), c)
		return
	}
	userID, _ := middleware.GetUserIDFromContext(c)
	isAdmin := middleware.IsSuperAdmin(c)
	if err := articleCommentService.Delete(c.Request.Context(), commentID, userID, isAdmin); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("评论删除成功", c)
}

func (a *ArticleCommentApi) List(c *gin.Context) {
	var req request.ArticleCommentListReq
	if err := routex.BindCheckStruct(c, &req); err != nil {
		response.FailWithRequest(err.Error(), c)
		return
	}
	req.Normalize()
	userID, _ := middleware.GetUserIDFromContext(c)
	list, total, err := articleCommentService.List(c.Request.Context(), req, userID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithPage(list, total, req.Page, req.PageSize, "评论列表获取成功", c)
}

func (a *ArticleCommentApi) Like(c *gin.Context) {
	var req request.ArticleCommentLikeReq
	if err := routex.BindCheckStruct(c, &req); err != nil {
		response.FailWithRequest(err.Error(), c)
		return
	}
	userID, _ := middleware.GetUserIDFromContext(c)
	count, err := articleCommentService.Like(c.Request.Context(), req, userID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(count, "操作成功", c)
}
