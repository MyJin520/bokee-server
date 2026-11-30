package response

import (
	"bokee/internal/mods/basic"
	"time"
)

// ArticleCommentUserInfo 评论者公开信息（脱敏：仅展示必要字段）
type ArticleCommentUserInfo struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

// ArticleCommentItemResp 文章评论列表项响应结构体
// replies 仅聚合一级回复，前端按两级结构展示；若存在更深层级，也统一挂在顶层评论下
type ArticleCommentItemResp struct {
	ID            uint                     `json:"id"`
	ArticleID     uint                     `json:"articleId"`
	RootID        uint                     `json:"rootId"`
	ParentID      uint                     `json:"parentId"`
	ReplyToUserID uint                     `json:"replyToUserId"`
	ReplyToUser   *ArticleCommentUserInfo  `json:"replyToUser"`
	Content       string                   `json:"content"`
	Images        []string                 `json:"images"`
	LikeCount     int                      `json:"likeCount"`
	IsAuthor      bool                     `json:"isAuthor"`
	User          *ArticleCommentUserInfo  `json:"user"`
	CreatedAt     time.Time                `json:"createdAt"`
	Replies       []ArticleCommentItemResp `json:"replies"`
}

// NewArticleCommentUserInfo 将用户模型转换为评论者公开信息
func NewArticleCommentUserInfo(user basic.User) *ArticleCommentUserInfo {
	return &ArticleCommentUserInfo{
		ID:     user.ID,
		Name:   user.Name,
		Avatar: user.Avatar,
	}
}

// NewArticleCommentItemResp 将评论模型转换为列表项响应结构体。
// user 传入评论人信息（查询失败时为零值，此时不返回用户对象，前端按匿名处理）；
// replyToUser 传入被回复人信息，仅当评论为回复时有值。
func NewArticleCommentItemResp(comment basic.ArticleComment, user basic.User, replyToUser *basic.User) *ArticleCommentItemResp {
	images := make([]string, 0, len(comment.Images))
	images = append(images, comment.Images...)

	resp := &ArticleCommentItemResp{
		ID:            comment.ID,
		ArticleID:     comment.ArticleID,
		RootID:        comment.RootID,
		ParentID:      comment.ParentID,
		ReplyToUserID: comment.ReplyToUserID,
		Content:       comment.Content,
		Images:        images,
		LikeCount:     comment.LikeCount,
		IsAuthor:      comment.UserID == comment.ArticleAuthorID,
		CreatedAt:     comment.CreatedAt,
		Replies:       make([]ArticleCommentItemResp, 0),
	}

	if user.ID != 0 {
		resp.User = NewArticleCommentUserInfo(user)
	}
	if replyToUser != nil && replyToUser.ID != 0 {
		resp.ReplyToUser = NewArticleCommentUserInfo(*replyToUser)
	}
	return resp
}
