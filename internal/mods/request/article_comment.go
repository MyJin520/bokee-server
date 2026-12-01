package request

type CreateArticleCommentReq struct {
	ArticleID uint     `json:"articleId" label:"文章ID" validate:"required"`
	Content   string   `json:"content" label:"评论内容" validate:"omitempty,max=1000"`
	Images    []string `json:"images" label:"评论图片" validate:"omitempty,max=9"`
	ParentID  uint     `json:"parentId" label:"父评论ID" validate:"omitempty"`
}
