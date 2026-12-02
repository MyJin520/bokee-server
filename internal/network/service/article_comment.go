package service

import (
	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
)

type ArticleCommentService struct{}

func (s *ArticleCommentService) Create(ctx context.Context, req request.CreateArticleCommentReq, userID uint) (*response.ArticleCommentCreateResp, error) {
	if userID <= 0 {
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
			global.Log.Error("发表评论失败：父评论不属于该文章",
				zap.Uint("parentID", req.ParentID), zap.Uint("articleID", req.ArticleID), zap.Uint("userID", userID))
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
	// 入库：Images 为 nil 时会被写成 NULL，统一补空切片，保证前端稳定拿到 []
	comment := basic.NewArticleComment(req.ArticleID, userID, article.UserID, rootID, req.ParentID, replyToUserID, content, req.Images)
	if comment.Images == nil {
		comment.Images = make([]string, 0)
	}
	if err := global.DB.WithContext(ctx).Create(comment).Error; err != nil {
		global.Log.Error("发表评论失败", zap.Error(err), zap.Uint("articleID", req.ArticleID), zap.Uint("userID", userID))
		return nil, fmt.Errorf("评论失败，请稍后重试")
	}
	global.Log.Info("发表评论成功", zap.Uint("commentID", comment.ID), zap.Uint("userID", userID))
	return response.NewArticleCommentCreateResp(comment.ID, rootID), nil
}

func (s *ArticleCommentService) Delete(ctx context.Context, commentID, userID uint, isAdmin bool) error {
	if userID == 0 {
		return fmt.Errorf("请登录后重试")
	}

	var comment basic.ArticleComment
	err := global.DB.WithContext(ctx).Where("id = ?", commentID).First(&comment).Error
	if err != nil {
		global.Log.Error("删除评论失败：查询评论异常", zap.Error(err), zap.Uint("commentID", commentID), zap.Uint("userID", userID))
		return fmt.Errorf("删除失败，请稍后重试")
	}

	// 权限：超管 / 评论人本人 / 文章作者，任一满足即可
	canDelete := isAdmin || comment.UserID == userID || comment.ArticleAuthorID == userID
	if !canDelete {
		global.Log.Error("删除评论失败：无权限",
			zap.Uint("commentID", commentID), zap.Uint("userID", userID),
			zap.Uint("commentAuthor", comment.UserID), zap.Uint("articleAuthor", comment.ArticleAuthorID))
		return fmt.Errorf("无此操作权限")
	}

	// 软删除：只删这一条，后代保留；目标是按参数查出的 comment，避免使用结构体复合字面量
	result := global.DB.WithContext(ctx).Delete(&comment)
	if result.Error != nil {
		global.Log.Error("删除评论失败", zap.Error(result.Error), zap.Uint("commentID", commentID))
		return fmt.Errorf("删除失败，请稍后重试")
	}
	if result.RowsAffected == 0 {
		global.Log.Error("删除评论失败：评论不存在或已被删除", zap.Uint("commentID", commentID), zap.Uint("userID", userID))
		return fmt.Errorf("评论不存在或已被删除")
	}

	global.Log.Info("删除评论成功",
		zap.Uint("commentID", commentID), zap.Uint("userID", userID),
		zap.Uint("rootID", comment.RootID), zap.Bool("isAdmin", isAdmin))
	return nil
}
