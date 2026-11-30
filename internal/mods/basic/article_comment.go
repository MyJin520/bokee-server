package basic

import (
	"gorm.io/datatypes"
)

type ArticleComment struct {
	BaseModel
	ArticleID       uint                        `gorm:"index:idx_article_id;comment:文章ID"`
	UserID          uint                        `gorm:"index:idx_user_id;comment:评论人ID"`
	ArticleAuthorID uint                        `gorm:"index:idx_author_id;comment:文章作者ID"`
	RootID          uint                        `gorm:"index:idx_root_id;default:0;comment:根评论ID (顶级评论为0，用于快速聚合子评论)"`
	ParentID        uint                        `gorm:"index:idx_parent_id;default:0;comment:父级评论ID (直接上级)"`
	ReplyToUserID   uint                        `gorm:"default:0;comment:被回复的用户ID (用于前端展示 '回复 @xxx')"`
	Content         string                      `gorm:"type:varchar(1000);comment:文本评论内容"`
	Images          datatypes.JSONSlice[string] `gorm:"type:json;default:'[]';comment:图片地址列表"`
	LikeCount       int                         `gorm:"default:0;comment:点赞数"`
}
