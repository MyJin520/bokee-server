package request

// CreateArticleCommentReq 创建评论
// 评论人固定取登录态，文章作者与根评论由服务端根据文章、父评论校验后写入
type CreateArticleCommentReq struct {
	ArticleID uint     `json:"articleId" label:"文章ID" validate:"required"`
	ParentID  uint     `json:"parentId" label:"父评论ID" validate:"omitempty"`
	Content   string   `json:"content" label:"评论文本" validate:"required,max=1000"`
	Images    []string `json:"images" label:"评论图片列表" validate:"omitempty"`
}

// ListArticleCommentReq 评论列表（按文章查、分页）
// sort 支持 hot（按点赞数倒序）与 new（按时间倒序），不传默认 new
type ListArticleCommentReq struct {
	ArticleID uint   `json:"articleId" label:"文章ID" validate:"required"`
	Sort      string `json:"sort" label:"排序方式" validate:"omitempty,oneof=hot new"`
	PageReq
}
