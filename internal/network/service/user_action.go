package service

import (
	"context"
	"fmt"

	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"bokee/pkg/imx"
	"bokee/pkg/redisx"

	"go.uber.org/zap"
	"gorm.io/gorm/clause"
)

type UserActionService struct{}

func (s *UserActionService) Create(ctx context.Context, req request.ActionCreateReq) error {
	userAction := basic.NewUserAction(req.UserID, req.TargetID, req.TargetType, req.ActionType)
	// 并发重复提交时依赖唯一索引去重（OnConflict DoNothing）
	result := global.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(userAction)
	if result.Error != nil {
		global.Log.Error("用户操作失败", zap.Error(result.Error),
			zap.Uint("userId", req.UserID), zap.String("targetType", req.TargetType),
			zap.Uint("targetId", req.TargetID), zap.String("actionType", req.ActionType))
		return fmt.Errorf("用户操作失败")
	}
	// RowsAffected == 0 表示记录已存在（重复操作），此时无需再清缓存
	if result.RowsAffected > 0 {
		global.Log.Info("用户操作成功",
			zap.Uint("actionId", userAction.ID),
			zap.Uint("userId", req.UserID),
			zap.String("targetType", req.TargetType),
			zap.Uint("targetId", req.TargetID),
			zap.String("actionType", req.ActionType),
		)
		s.clearMutualFollowCache(ctx, req.UserID, req.TargetID, req.TargetType, req.ActionType)
	}
	return nil
}

func (s *UserActionService) Delete(ctx context.Context, actionId, userId uint) error {
	// 删除前先查出目标信息，用于校验归属并清理缓存
	var ua basic.UserAction
	if err := global.DB.WithContext(ctx).Where("id = ? AND user_id = ?", actionId, userId).First(&ua).Error; err != nil {
		global.Log.Error("用户操作删除失败：不存在或无权操作", zap.Uint("actionId", actionId), zap.Uint("userId", userId))
		return fmt.Errorf("用户操作不存在")
	}

	if err := global.DB.WithContext(ctx).Delete(&ua).Error; err != nil {
		global.Log.Error("用户操作删除失败", zap.Error(err), zap.Uint("actionId", actionId), zap.Uint("userId", userId))
		return fmt.Errorf("用户操作失败")
	}

	global.Log.Info("用户操作删除成功",
		zap.Uint("actionId", actionId),
		zap.Uint("userId", ua.UserID),
		zap.String("targetType", ua.TargetType),
		zap.Uint("targetId", ua.TargetID),
		zap.String("actionType", ua.ActionType),
	)
	s.clearMutualFollowCache(ctx, ua.UserID, ua.TargetID, ua.TargetType, ua.ActionType)
	return nil
}

func (s *UserActionService) List(ctx context.Context, req request.ActionListReq, userId uint) ([]response.UserActionListResponse, int64, error) {
	switch req.TargetType {
	case "article":
		if req.ActionType != "like" && req.ActionType != "bookmark" {
			return nil, 0, fmt.Errorf("文章目标仅支持点赞或收藏")
		}
	case "author":
		if req.ActionType != "follow" {
			return nil, 0, fmt.Errorf("作者目标仅支持关注")
		}
	default:
		return nil, 0, fmt.Errorf("不支持的目标类型")
	}

	var total int64
	if err := global.DB.WithContext(ctx).Model(&basic.UserAction{}).
		Where("user_id = ? AND target_type = ? AND action_type = ?", userId, req.TargetType, req.ActionType).
		Count(&total).Error; err != nil {
		global.Log.Error("统计用户操作记录数异常", zap.Error(err))
		return nil, 0, fmt.Errorf("统计用户操作记录数异常")
	}

	baseSelect := "ua.id AS action_id, ua.target_type, ua.target_id"
	query := global.DB.WithContext(ctx).Table("user_actions AS ua").
		Where("ua.user_id = ? AND ua.target_type = ? AND ua.action_type = ?", userId, req.TargetType, req.ActionType).
		Order("ua.id DESC").
		Offset(req.Offset()).
		Limit(req.PageSize)

	switch req.TargetType {
	case "article":
		query = query.Select(baseSelect + ", t.title AS target_title").
			Joins("LEFT JOIN articles t ON t.id = ua.target_id")
	case "author":
		query = query.Select(baseSelect + ", t.name AS target_title, t.avatar AS target_avatar").
			Joins("LEFT JOIN users t ON t.id = ua.target_id")
	}

	var list []response.UserActionListResponse
	if err := query.Scan(&list).Error; err != nil {
		global.Log.Error("查询用户操作记录列表异常", zap.Error(err))
		return nil, 0, fmt.Errorf("查询用户操作记录列表异常")
	}
	if list == nil {
		list = []response.UserActionListResponse{}
	}
	return list, total, nil
}

// clearMutualFollowCache 关注/取关后清理私信互关缓存
func (s *UserActionService) clearMutualFollowCache(ctx context.Context, userId, targetId uint, targetType, actionType string) {
	if targetType != "author" || actionType != "follow" {
		return
	}
	if err := redisx.Delete(ctx, imx.MutualFollowKey(userId, targetId)); err != nil {
		global.Log.Error("清除互关缓存失败",
			zap.Uint("userId", userId),
			zap.Uint("targetId", targetId),
			zap.Error(err))
	}
}
