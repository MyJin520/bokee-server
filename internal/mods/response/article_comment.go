package response

import (
	"time"

	"bokee/internal/mods/basic"
)

type ArticleCommentCreateResp struct {
	CommentID uint `json:"commentId"`
	RootID    uint `json:"rootId"`
}

func NewArticleCommentCreateResp(commentID, rootID uint) *ArticleCommentCreateResp {
	return &ArticleCommentCreateResp{
		CommentID: commentID,
		RootID:    rootID,
	}
}

type ArticleCommentUserInfo struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

type ArticleCommentItemResp struct {
	ID            uint                    `json:"id"`
	ArticleID     uint                    `json:"articleId"`
	UserID        uint                    `json:"userId"`
	RootID        uint                    `json:"rootId"`
	ParentID      uint                    `json:"parentId"`
	ReplyToUserID uint                    `json:"replyToUserId"`
	Content       string                  `json:"content"`
	Images        []string                `json:"images"`
	LikeCount     int                     `json:"likeCount"`
	IsLiked       bool                    `json:"isLiked"`
	User          ArticleCommentUserInfo  `json:"user"`
	ReplyToUser   *ArticleCommentUserInfo `json:"replyToUser,omitempty"`
	CreatedAt     time.Time               `json:"createdAt"`
}

type ArticleCommentThreadResp struct {
	ArticleCommentItemResp
	Replies []ArticleCommentItemResp `json:"replies"`
}

func NewArticleCommentItemResp(comment basic.ArticleComment, users map[uint]basic.User, liked bool) ArticleCommentItemResp {
	images := make([]string, 0, len(comment.Images))
	images = append(images, comment.Images...)
	user := users[comment.UserID]
	item := ArticleCommentItemResp{
		ID:            comment.ID,
		ArticleID:     comment.ArticleID,
		UserID:        comment.UserID,
		RootID:        comment.RootID,
		ParentID:      comment.ParentID,
		ReplyToUserID: comment.ReplyToUserID,
		Content:       comment.Content,
		Images:        images,
		LikeCount:     comment.LikeCount,
		IsLiked:       liked,
		User:          ArticleCommentUserInfo{ID: comment.UserID, Name: user.Name, Avatar: user.Avatar},
		CreatedAt:     comment.CreatedAt,
	}
	if comment.ReplyToUserID != 0 {
		replyTo := users[comment.ReplyToUserID]
		item.ReplyToUser = &ArticleCommentUserInfo{ID: comment.ReplyToUserID, Name: replyTo.Name, Avatar: replyTo.Avatar}
	}
	return item
}

// LikeCountResp 点赞操作后的最新点赞数
type LikeCountResp struct {
	LikeCount int `json:"likeCount"`
}

func NewLikeCountResp(likeCount int) *LikeCountResp {
	return &LikeCountResp{LikeCount: likeCount}
}
