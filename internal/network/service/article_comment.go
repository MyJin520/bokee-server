package service

import (
	"bokee/internal/assistive/commentlike"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ArticleCommentService struct{}

// List 按顶级评论分页，返回每条顶级评论下未删除的回复。
// userID 为当前登录用户（游客为 0），用于标记每条评论是否已被其点赞。
func (s *ArticleCommentService) List(ctx context.Context, req request.ArticleCommentListReq, userID uint) ([]response.ArticleCommentThreadResp, int64, error) {
	var article basic.Article
	if err := global.DB.WithContext(ctx).Select("id", "user_id", "is_show").First(&article, req.ArticleID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, fmt.Errorf("文章不存在")
		}
		global.Log.Error("查询评论所属文章失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
	}

	// 私密文章的评论仅作者本人可见（userID 为 0 表示游客）
	if !article.IsShow && article.UserID != userID {
		return nil, 0, fmt.Errorf("无权查看")
	}

	query := global.DB.WithContext(ctx).Model(&basic.ArticleComment{}).
		Where("article_id = ? AND root_id = 0", req.ArticleID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		global.Log.Error("统计顶级评论失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
	}

	var roots []basic.ArticleComment
	if err := query.Order("id DESC").Offset(req.Offset()).Limit(req.PageSize).Find(&roots).Error; err != nil {
		global.Log.Error("查询顶级评论失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
	}
	list := make([]response.ArticleCommentThreadResp, 0, len(roots))
	if len(roots) == 0 {
		return list, total, nil
	}

	rootIDs := make([]uint, 0, len(roots))
	for _, root := range roots {
		rootIDs = append(rootIDs, root.ID)
	}
	var replies []basic.ArticleComment
	if err := global.DB.WithContext(ctx).Where("article_id = ? AND root_id IN ?", req.ArticleID, rootIDs).
		Order("id ASC").Find(&replies).Error; err != nil {
		global.Log.Error("查询评论回复失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
	}

	userIDs := make([]uint, 0, len(roots)+len(replies)*2)
	seen := make(map[uint]struct{}, cap(userIDs))
	addUser := func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		userIDs = append(userIDs, id)
	}
	for _, comment := range roots {
		addUser(comment.UserID)
	}
	for _, comment := range replies {
		addUser(comment.UserID)
		addUser(comment.ReplyToUserID)
	}
	allComments := make([]*basic.ArticleComment, 0, len(roots)+len(replies))
	for i := range roots {
		allComments = append(allComments, &roots[i])
	}
	for i := range replies {
		allComments = append(allComments, &replies[i])
	}
	keys := make([]string, len(allComments))
	for i, comment := range allComments {
		keys[i] = commentlike.CountKey(comment.ID)
	}
	for start := 0; start < len(keys); start += 500 {
		end := start + 500
		if end > len(keys) {
			end = len(keys)
		}
		values, err := global.Redis.MGet(ctx, keys[start:end]...).Result()
		if err != nil {
			return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
		}
		for i, value := range values {
			if value == nil {
				continue
			}
			count, err := strconv.Atoi(value.(string))
			if err != nil {
				return nil, 0, fmt.Errorf("评论点赞缓存数据异常")
			}
			allComments[start+i].LikeCount = count
		}
	}
	likedMap := make(map[uint]bool, len(allComments))
	if userID != 0 {
		commentIDs := make([]uint, len(allComments))
		for i, comment := range allComments {
			commentIDs[i] = comment.ID
		}
		liked, err := commentlike.LikedByMany(ctx, userID, commentIDs)
		if err != nil {
			return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
		}
		likedMap = liked
	}
	var users []basic.User
	if err := global.DB.WithContext(ctx).Select("id", "name", "avatar").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		global.Log.Error("查询评论用户信息失败", zap.Error(err), zap.Uint("articleID", req.ArticleID))
		return nil, 0, fmt.Errorf("查询评论列表失败，请稍后重试")
	}
	userMap := make(map[uint]basic.User, len(users))
	for _, user := range users {
		userMap[user.ID] = user
	}

	rootIndex := make(map[uint]int, len(roots))
	for _, root := range roots {
		rootIndex[root.ID] = len(list)
		list = append(list, response.ArticleCommentThreadResp{
			ArticleCommentItemResp: response.NewArticleCommentItemResp(root, userMap, likedMap[root.ID]),
			Replies:                make([]response.ArticleCommentItemResp, 0),
		})
	}
	for _, reply := range replies {
		if index, ok := rootIndex[reply.RootID]; ok {
			list[index].Replies = append(list[index].Replies, response.NewArticleCommentItemResp(reply, userMap, likedMap[reply.ID]))
		}
	}
	return list, total, nil
}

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

	// 私密文章仅作者本人可评论
	if !article.IsShow && article.UserID != userID {
		return nil, fmt.Errorf("无权查看")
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

func (s *ArticleCommentService) Like(ctx context.Context, req request.ArticleCommentLikeReq, userID uint) (*response.LikeCountResp, error) {
	if userID == 0 {
		return nil, fmt.Errorf("请登录后重试")
	}
	var comment basic.ArticleComment
	if err := global.DB.WithContext(ctx).Select("id").First(&comment, req.CommentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("评论不存在")
		}
		return nil, fmt.Errorf("操作失败，请稍后重试")
	}
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("操作失败，请稍后重试")
	}
	count, err := commentlike.Change(ctx, req.CommentID, userID, req.Action, hex.EncodeToString(tokenBytes))
	if err != nil {
		global.Log.Error("评论点赞失败", zap.Error(err), zap.Uint("commentID", req.CommentID),
			zap.Uint("userID", userID), zap.String("action", req.Action))
		return nil, fmt.Errorf("操作失败，请稍后重试")
	}
	return response.NewLikeCountResp(int(count)), nil
}
