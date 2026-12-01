package service

import (
	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ArticleCommentService struct{}

func (s *ArticleCommentService) Create(ctx *gin.Context, req request.CreateArticleCommentReq, cruID uint) (*response.ArticleCommentCreateResp, error) {
	if cruID <= 0 {
		return nil, fmt.Errorf("请登录后重试")
	}
	content := strings.TrimSpace(req.Content)
	if content == "" && len(req.Images) == 0 {
		return nil, fmt.Errorf("评论内容不能为空")
	}
	// 校验文章是否存在
	var article basic.Article
	err := global.DB.WithContext(ctx).Where("id = ?", req.ArticleID).First(&article).Error
	if err != nil {
		global.Log.Error("发表评论失败：查询文章异常", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, fmt.Errorf("评论失败，请稍后重试")
	}

	// 推导回复节点
	var rootID, replyToUserID uint
	if req.ParentID != 0 {
		var parent basic.ArticleComment
		err := global.DB.WithContext(ctx).Where("id = ?", req.ParentID).First(&parent).Error
		if err != nil {
			global.Log.Error("发表评论失败：查询父评论异常", zap.Error(err), zap.Uint("parentID", req.ParentID))
			return nil, fmt.Errorf("评论失败，请稍后再试")
		}
		// 校验查询的父评论是否属于同一篇文章
		if req.ArticleID != parent.ArticleID {
			global.Log.Warn("发表评论失败：父评论不属于该文章", zap.Uint("parentID", req.ParentID), zap.Uint("articleID", req.ArticleID))
			return nil, fmt.Errorf("回复的评论不存在")
		}
		// 父评论是顶级评论时，rootID 就指向父评论自身；否则沿用父评论的 rootID
		if parent.RootID == 0 {
			rootID = parent.ID
		} else {
			rootID = parent.RootID
		}
		// 回复的用户就是父节点的用户
		replyToUserID = parent.UserID
	}
	// 入库
	comment := basic.NewArticleComment(req.ArticleID, cruID, article.UserID, rootID, req.ParentID, replyToUserID, content, req.Images)
	if err := global.DB.WithContext(ctx).Create(comment).Error; err != nil {
		global.Log.Error("发表评论失败", zap.Error(err), zap.Uint("articleID", req.ArticleID), zap.Uint("userID", cruID))
		return nil, fmt.Errorf("评论失败，请稍后重试")
	}
	global.Log.Info("发表评论成功", zap.Uint("commentID", comment.ID), zap.Uint("userID", cruID))
	return response.NewArticleCommentCreateResp(comment.ID, rootID), nil
}
