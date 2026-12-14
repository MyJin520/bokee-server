package service

import (
	"context"
	"errors"
	"fmt"

	"bokee/global"
	"bokee/internal/mods/basic"
	"bokee/internal/mods/request"
	"bokee/internal/mods/response"
	"bokee/pkg/commons"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ArticleService struct{}

func (a *ArticleService) Create(ctx context.Context, req request.CreateArticleRequest, userId uint) error {
	newArticle := basic.NewArticle(userId, req.Title, req.Content, req.Summary, req.Cover, *req.IsShow)
	if err := global.DB.WithContext(ctx).Create(newArticle).Error; err != nil {
		global.Log.Error("发表文章失败", zap.Error(err), zap.Uint("userID", userId))
		return fmt.Errorf("文章发表失败，请稍后重试")
	}
	global.Log.Info("发表文章成功", zap.Uint("articleID", newArticle.ID), zap.Uint("userID", userId))
	return nil
}

// getOwnedArticle 查询指定文章并校验当前用户是否为作者，
// 文章不存在、查询失败或非作者时返回对应错误
func getOwnedArticle(ctx context.Context, id, userId uint) (*basic.Article, error) {
	var article basic.Article
	err := global.DB.WithContext(ctx).Where("id = ?", id).First(&article).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("文章不存在")
		}
		global.Log.Error("查询文章失败", zap.Error(err), zap.Uint("articleID", id))
		return nil, fmt.Errorf("查询文章失败，请稍后重试")
	}
	if err := commons.CheckOwnership(article, userId); err != nil {
		return nil, err
	}
	return &article, nil
}

func (a *ArticleService) Update(ctx context.Context, req request.UpdateArticleRequest, userId uint) error {
	article, err := getOwnedArticle(ctx, req.ID, userId)
	if err != nil {
		return err
	}

	updates := commons.StructToUpdateMap(req)
	delete(updates, "id")

	if len(updates) == 0 {
		return nil
	}

	result := global.DB.WithContext(ctx).Model(article).Updates(updates)
	if result.Error != nil {
		global.Log.Error("更新文章失败", zap.Error(result.Error), zap.Uint("articleID", req.ID))
		return fmt.Errorf("文章更新失败，请稍后重试")
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("文章更新失败，可能没有变化")
	}
	global.Log.Info("更新文章成功", zap.Uint("articleID", req.ID), zap.Uint("userID", userId))
	return nil
}

func (a *ArticleService) Delete(ctx context.Context, id uint, userId uint) error {
	article, err := getOwnedArticle(ctx, id, userId)
	if err != nil {
		return err
	}

	result := global.DB.WithContext(ctx).Delete(article)
	if result.Error != nil {
		global.Log.Error("删除文章失败", zap.Error(result.Error), zap.Uint("articleID", id))
		return fmt.Errorf("文章删除失败，请稍后重试")
	}
	if result.RowsAffected == 0 {
		global.Log.Error("删除文章失败：文章不存在", zap.Uint("articleID", id))
		return fmt.Errorf("文章不存在")
	}
	global.Log.Info("删除文章成功", zap.Uint("articleID", id))
	return nil
}

// GetInfo 查询文章详情。私密文章仅作者本人可见；公开文章对所有人可见。
func (a *ArticleService) GetInfo(ctx context.Context, id uint, userId uint) (*response.ArticleInfoResp, error) {
	var article basic.Article
	err := global.DB.WithContext(ctx).Where("id = ?", id).First(&article).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("文章不存在")
		}
		global.Log.Error("查询文章详情失败", zap.Error(err), zap.Uint("articleID", id))
		return nil, fmt.Errorf("查询文章失败，请稍后重试")
	}

	// 私密文章仅作者本人可查看（userId 为 0 表示游客），游客与登录的非作者统一返回“无权查看”
	if !article.IsShow && article.UserID != userId {
		return nil, fmt.Errorf("无权查看")
	}

	// 公开文章每次访问阅读量 +1（原子自增，作者本人访问不计）
	if article.IsShow && article.UserID != userId {
		if err := global.DB.WithContext(ctx).Model(&basic.Article{}).Where("id = ?", id).
			UpdateColumn("view_count", gorm.Expr("view_count + ?", 1)).Error; err != nil {
			global.Log.Error("文章阅读量自增失败", zap.Error(err), zap.Uint("articleID", id))
		}
	}

	// 关联查询作者信息
	var user basic.User
	if err := global.DB.WithContext(ctx).Select("id", "name", "avatar").
		Where("id = ?", article.UserID).First(&user).Error; err != nil {
		global.Log.Error("查询文章作者信息失败", zap.Error(err), zap.Uint("userID", article.UserID))
	}

	// 批量统计该文章的收藏数与点赞数
	favorites, likes := batchCountActions(ctx, []uint{article.ID})

	resp := response.NewArticleInfoResp(article, user)
	resp.FavoriteCount = favorites[article.ID]
	resp.LikeCount = likes[article.ID]
	return resp, nil
}

func (a *ArticleService) ListByUser(ctx context.Context, userId uint, pageReq request.PageReq) ([]response.ArticleListItemResp, int64, error) {
	db := global.DB.WithContext(ctx).
		Model(&basic.Article{}).
		Where("user_id = ? AND is_show = ?", userId, true)

	return buildArticleList(ctx, db, pageReq)
}

// List 分页查询所有公开文章
func (a *ArticleService) List(ctx context.Context, req request.ArticleQueryListReq) ([]response.ArticleListItemResp, int64, error) {
	db := global.DB.WithContext(ctx).
		Model(&basic.Article{}).
		Where("articles.is_show = ?", true)
	if req.UserName != "" {
		db = db.Joins("JOIN users ON users.id = articles.user_id").
			Where("users.name LIKE ?", "%"+req.UserName+"%")
	}
	db = applyArticleFilters(db, req)

	return buildArticleList(ctx, db, req.PageReq)
}

// ListByMe 分页查询当前用户自己的所有私密文章
func (a *ArticleService) ListByMe(ctx context.Context, req request.ArticleQueryListReq, userId uint) ([]response.ArticleListItemResp, int64, error) {
	db := global.DB.WithContext(ctx).
		Model(&basic.Article{}).
		Where("articles.is_show = ? AND articles.user_id = ?", false, userId)
	db = applyArticleFilters(db, req)

	return buildArticleList(ctx, db, req.PageReq)
}

// applyArticleFilters 按请求条件追加文章筛选（标题/摘要）
func applyArticleFilters(db *gorm.DB, req request.ArticleQueryListReq) *gorm.DB {
	if req.Title != "" {
		db = db.Where("articles.title LIKE ?", "%"+req.Title+"%")
	}
	if req.Summary != "" {
		db = db.Where("articles.summary LIKE ?", "%"+req.Summary+"%")
	}
	return db
}

// buildArticleList 统一处理分页查询：统计总数、分页取数、批量统计互动数据并组装响应
func buildArticleList(ctx context.Context, db *gorm.DB, pageReq request.PageReq) ([]response.ArticleListItemResp, int64, error) {
	var total int64
	if err := db.Count(&total).Error; err != nil {
		global.Log.Error("统计文章总数失败", zap.Error(err))
		return nil, 0, fmt.Errorf("查询文章列表失败，请稍后重试")
	}

	var articles []basic.Article
	if total > 0 {
		if err := db.Select("articles.*").
			Order("articles.is_top DESC, articles.id DESC").
			Offset(pageReq.Offset()).
			Limit(pageReq.PageSize).
			Find(&articles).Error; err != nil {
			global.Log.Error("查询文章列表失败", zap.Error(err))
			return nil, 0, fmt.Errorf("查询文章列表失败，请稍后重试")
		}
	} else {
		return []response.ArticleListItemResp{}, 0, nil
	}

	ids := make([]uint, 0, len(articles))
	for _, article := range articles {
		ids = append(ids, article.ID)
	}
	favorites, likes := batchCountActions(ctx, ids)

	list := make([]response.ArticleListItemResp, 0, len(articles))
	for _, article := range articles {
		resp := response.NewArticleListItemResp(article)
		resp.FavoriteCount = favorites[article.ID]
		resp.LikeCount = likes[article.ID]
		list = append(list, *resp)
	}
	return list, total, nil
}

// batchCountActions 一次分组查询批量统计一组文章的收藏数与点赞数，
// 返回 articleID -> 收藏数 与 articleID -> 点赞数 两个 map
func batchCountActions(ctx context.Context, articleIDs []uint) (map[uint]int, map[uint]int) {
	favorites := make(map[uint]int, len(articleIDs))
	likes := make(map[uint]int, len(articleIDs))
	if len(articleIDs) == 0 {
		return favorites, likes
	}

	type actionCountRow struct {
		ActionType string
		TargetID   uint
		Count      int
	}
	var rows []actionCountRow
	err := global.DB.WithContext(ctx).Model(&basic.UserAction{}).
		Select("action_type, target_id, COUNT(*) AS count").
		Where("target_id IN ? AND target_type = ?", articleIDs, "article").
		Group("action_type, target_id").
		Scan(&rows).Error
	if err != nil {
		global.Log.Error("批量统计文章互动数据失败", zap.Error(err))
		return favorites, likes
	}
	for _, row := range rows {
		switch row.ActionType {
		case "bookmark":
			favorites[row.TargetID] = row.Count
		case "like":
			likes[row.TargetID] = row.Count
		}
	}
	return favorites, likes
}
