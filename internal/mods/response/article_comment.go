package response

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
