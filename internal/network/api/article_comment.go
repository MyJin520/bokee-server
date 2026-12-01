package api

import (
	"bokee/internal/network/service"

	"github.com/gin-gonic/gin"
)

type ArticleCommentApi struct{}

var articleCommentService = &service.ArticleCommentService{}

func (a *ArticleCommentApi) List(c *gin.Context) {

}

func (a *ArticleCommentApi) Create(c *gin.Context) {

}

func (a *ArticleCommentApi) Delete(c *gin.Context) {

}
