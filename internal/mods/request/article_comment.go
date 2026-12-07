package request

// CreateArticleCommentReq 发表评论请求体
// Content 与 Images 至少填一项：由 required_without 在请求校验层拦截，错误统一走 FailWithRequest
type CreateArticleCommentReq struct {
	ArticleID uint     `json:"articleId" label:"文章ID" validate:"required"`
	Content   string   `json:"content" label:"评论内容" validate:"required_without=Images,max=1000"`
	Images    []string `json:"images" label:"评论图片" validate:"omitempty,max=9"`
	ParentID  uint     `json:"parentId" label:"父评论ID" validate:"omitempty"`
}

// ArticleCommentListReq 按文章分页查询顶级评论
type ArticleCommentListReq struct {
	ArticleID uint `json:"articleId" label:"文章ID" validate:"required"`
	PageReq
}

type ArticleCommentLikeReq struct {
	Action    string `json:"action" label:"用户行为" validate:"required,oneof=like unlike"`
	CommentID uint   `json:"commentId" label:"评论ID" validate:"required"`
}
