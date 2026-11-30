package service

import (
	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"errors"
	"fmt"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ArticleCommentService struct{}

// Create 发表评论：评论人取登录态，文章作者取文章数据，回复关系取父评论，避免客户端伪造
// 返回新建评论的完整视图，前端可直接使用真实评论 ID 继续回复或删除
func (s *ArticleCommentService) Create(req request.CreateArticleCommentReq, currentUserID uint) (*response.ArticleCommentItemResp, error) {
	if currentUserID == 0 {
		return nil, fmt.Errorf("请先登录后再评论")
	}

	var article basic.Article
	if err := global.DB.Select("id", "user_id").Where("id = ?", req.ArticleID).First(&article).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("文章不存在")
		}
		global.Log.Error("查询评论所属文章失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, fmt.Errorf("发布文章评论失败，请稍后再试")
	}

	rootID, parentID, replyToUserID := uint(0), uint(0), uint(0)
	if req.ParentID != 0 {
		var parent basic.ArticleComment
		if err := global.DB.Select("id", "article_id", "root_id", "user_id").
			Where("id = ?", req.ParentID).First(&parent).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("要回复的评论不存在")
			}
			global.Log.Error("查询父评论失败", zap.Error(err), zap.Uint("parentID", req.ParentID))
			return nil, fmt.Errorf("发布文章评论失败，请稍后再试")
		}
		if parent.ArticleID != req.ArticleID {
			return nil, fmt.Errorf("要回复的评论不属于该文章")
		}
		parentID = parent.ID
		// 二级回复只保留一层：回复某条回复时，仍挂到它所属的顶层评论下
		rootID = parent.RootID
		if rootID == 0 {
			rootID = parent.ID
		}
		replyToUserID = parent.UserID
	}

	newArticleComment := basic.NewArticleComment(req.ArticleID, currentUserID, article.UserID, rootID, parentID, replyToUserID, req.Content, req.Images)
	if err := global.DB.Create(newArticleComment).Error; err != nil {
		global.Log.Error("发表文章评论失败", zap.Error(err), zap.Uint("userID", currentUserID))
		return nil, fmt.Errorf("发布文章评论失败，请稍后再试")
	}

	userIDs := []uint{currentUserID}
	if replyToUserID != 0 {
		userIDs = append(userIDs, replyToUserID)
	}
	userMap := batchLoadUserByIDs(userIDs)

	return response.NewArticleCommentItemResp(*newArticleComment, userMap[currentUserID], findReplyToUser(userMap, replyToUserID)), nil
}

func (s *ArticleCommentService) Delete(id, userID uint) error {
	var comment basic.ArticleComment
	if err := global.DB.First(&comment, id).Error; err != nil {
		return fmt.Errorf("评论不存在")
	}

	if comment.UserID != userID && comment.ArticleAuthorID != userID {
		return fmt.Errorf("无权删除该评论")
	}
	// 删除顶层评论时一并删除其下的回复，避免留下无处展示的孤儿数据
	err := global.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&comment).Error; err != nil {
			return err
		}
		if comment.RootID != 0 {
			return nil
		}
		return tx.Where("root_id = ?", comment.ID).Delete(&basic.ArticleComment{}).Error
	})
	if err != nil {
		global.Log.Error("删除文章评论失败", zap.Error(err), zap.Uint("commentID", id))
		return fmt.Errorf("删除文章评论失败，请稍后再试")
	}
	return nil
}

func (s *ArticleCommentService) List(req request.ListArticleCommentReq) ([]response.ArticleCommentItemResp, int64, error) {
	// total 统计该文章下的全部评论（含回复），分页仍只针对顶层评论，回复随父评论一起返回
	var total int64
	if err := global.DB.Model(&basic.ArticleComment{}).
		Where("article_id = ?", req.ArticleID).
		Count(&total).Error; err != nil {
		global.Log.Error("统计文章评论总数失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询文章评论列表失败，请稍后重试")
	}

	rootQuery := global.DB.Model(&basic.ArticleComment{}).
		Where("article_id = ? AND root_id = ?", req.ArticleID, 0)

	order := "id DESC"
	if req.Sort == "hot" {
		order = "like_count DESC, id DESC"
	}

	var roots []basic.ArticleComment
	if err := rootQuery.Order(order).
		Offset(req.Offset()).
		Limit(req.PageSize).
		Find(&roots).Error; err != nil {
		global.Log.Error("查询文章评论列表失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询文章评论列表失败，请稍后重试")
	}
	if len(roots) == 0 {
		return make([]response.ArticleCommentItemResp, 0), total, nil
	}

	rootIDs := make([]uint, 0, len(roots))
	for _, root := range roots {
		rootIDs = append(rootIDs, root.ID)
	}

	// 一次性取出本页顶层评论下的全部回复，按发表时间正序，避免逐条查询
	var replies []basic.ArticleComment
	if err := global.DB.Where("article_id = ? AND root_id IN ?", req.ArticleID, rootIDs).
		Order("id ASC").
		Find(&replies).Error; err != nil {
		global.Log.Error("查询文章评论回复失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询文章评论列表失败，请稍后重试")
	}

	// 批量加载评论人与被回复人信息，避免逐条查询
	userMap := batchLoadUserByIDs(collectCommentUserIDs(roots, replies))

	replyMap := make(map[uint][]response.ArticleCommentItemResp, len(roots))
	for _, reply := range replies {
		user := userMap[reply.UserID]
		item := response.NewArticleCommentItemResp(reply, user, findReplyToUser(userMap, reply.ReplyToUserID))
		replyMap[reply.RootID] = append(replyMap[reply.RootID], *item)
	}

	list := make([]response.ArticleCommentItemResp, 0, len(roots))
	for _, root := range roots {
		resp := response.NewArticleCommentItemResp(root, userMap[root.UserID], findReplyToUser(userMap, root.ReplyToUserID))
		if items, ok := replyMap[root.ID]; ok {
			resp.Replies = items
		}
		list = append(list, *resp)
	}
	return list, total, nil
}

// collectCommentUserIDs 汇总评论人与被回复人的用户ID并去重，供批量查询用户信息
func collectCommentUserIDs(groups ...[]basic.ArticleComment) []uint {
	seen := make(map[uint]struct{}, 16)
	ids := make([]uint, 0, 16)
	for _, group := range groups {
		for _, comment := range group {
			for _, userID := range []uint{comment.UserID, comment.ReplyToUserID} {
				if userID == 0 {
					continue
				}
				if _, ok := seen[userID]; ok {
					continue
				}
				seen[userID] = struct{}{}
				ids = append(ids, userID)
			}
		}
	}
	return ids
}

// findReplyToUser 从批量查询结果中取被回复人信息，缺失时返回 nil（评论人已注销等情况）
func findReplyToUser(userMap map[uint]basic.User, userID uint) *basic.User {
	if userID == 0 {
		return nil
	}
	user, ok := userMap[userID]
	if !ok {
		return nil
	}
	return &user
}
