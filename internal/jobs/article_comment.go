package jobs

import (
	"bokee/internal/assistive/commentlike"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bokee/global"

	"bokee/pkg/redisx"
)

const batchSize = 500
const releaseLockScript = `if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end return 0`

type likeSnapshot struct {
	id    uint
	count string
	value int64
	token string
}

// SyncCommentLikesToDB writes existing comments in batches and clears only committed snapshots.
func SyncCommentLikesToDB(ctx context.Context) (int, error) {
	pattern := redisx.BuildKey("comment", "like", "count", "*")
	keys, err := redisx.ScanKeys(ctx, pattern)
	if err != nil {
		return 0, err
	}
	processed := 0
	for start := 0; start < len(keys); start += batchSize {
		end := start + batchSize
		if end > len(keys) {
			end = len(keys)
		}
		batch := keys[start:end]
		readKeys := make([]string, 0, len(batch)*2)
		ids := make([]uint, 0, len(batch))
		for _, key := range batch {
			id, err := strconv.ParseUint(strings.TrimPrefix(key, strings.TrimSuffix(pattern, "*")), 10, strconv.IntSize)
			if err != nil || id == 0 {
				continue
			}
			ids = append(ids, uint(id))
			readKeys = append(readKeys, key, commentlike.DirtyKey(uint(id)))
		}
		if len(ids) == 0 {
			continue
		}
		values, err := global.Redis.MGet(ctx, readKeys...).Result()
		if err != nil {
			return processed, fmt.Errorf("读取点赞快照: %w", err)
		}
		snapshots := make([]likeSnapshot, 0, len(ids))
		for i, id := range ids {
			if values[i*2] == nil {
				continue
			}
			count := values[i*2].(string)
			value, err := strconv.ParseInt(count, 10, 32)
			if err != nil {
				return processed, fmt.Errorf("评论 %d 点赞数无效: %w", id, err)
			}
			var token string
			if values[i*2+1] != nil {
				token = values[i*2+1].(string)
			}
			snapshots = append(snapshots, likeSnapshot{id: id, count: count, value: value, token: token})
		}
		if len(snapshots) == 0 {
			continue
		}
		var sql strings.Builder
		sql.WriteString("UPDATE article_comments SET like_count = CASE id")
		args := make([]any, 0, len(snapshots)*3)
		for _, item := range snapshots {
			sql.WriteString(" WHEN ? THEN ?")
			args = append(args, item.id, item.value)
		}
		sql.WriteString(" END WHERE deleted_at IS NULL AND id IN (")
		for i, item := range snapshots {
			if i > 0 {
				sql.WriteByte(',')
			}
			sql.WriteByte('?')
			args = append(args, item.id)
		}
		sql.WriteByte(')')
		if err := global.DB.WithContext(ctx).Exec(sql.String(), args...).Error; err != nil {
			return processed, fmt.Errorf("批量更新评论点赞数: %w", err)
		}
		for _, item := range snapshots {
			if err := commentlike.Clear(ctx, item.id, item.token, item.count); err != nil {
				return processed, err
			}
		}
		processed += len(snapshots)
	}
	return processed, nil
}

// RunSyncCommentLikes prevents overlapping jobs across service instances.
func RunSyncCommentLikes(ctx context.Context) (int, error) {
	key := redisx.BuildKey("comment", "like", "sync-lock")
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return 0, err
	}
	token := hex.EncodeToString(tokenBytes)
	locked, err := global.Redis.SetNX(ctx, key, token, 3*time.Minute).Result()
	if err != nil {
		return 0, err
	}
	if !locked {
		return 0, nil
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		global.Redis.Eval(releaseCtx, releaseLockScript, []string{key}, token)
	}()
	return SyncCommentLikesToDB(ctx)
}
