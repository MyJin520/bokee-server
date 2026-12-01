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
	cruID, _ := middleware.GetUserIDFromContext(c)
	resp, err := articleCommentService.Create(c, req, cruID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(resp, "评论成功", c)
}

func (a *ArticleCommentApi) Delete(c *gin.Context) {

}

func (a *ArticleCommentApi) List(c *gin.Context) {

}
