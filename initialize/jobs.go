package initialize

import (
	"context"
	"time"

	"bokee/global"
	"bokee/internal/jobs"

	"go.uber.org/zap"
)

func RunJobs() {
	go func() {
		ticker := time.NewTicker(3 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			count, err := jobs.RunSyncCommentLikes(ctx)
			cancel()
			if err != nil {
				global.Log.Error("同步评论点赞数失败", zap.Error(err))
			} else if count > 0 {
				global.Log.Info("同步评论点赞数完成", zap.Int("count", count))
			}
		}
	}()
}
