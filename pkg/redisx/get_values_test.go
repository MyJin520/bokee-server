package redisx

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
)

// CommentLikeStat 单条评论的点赞缓存快照
type CommentLikeStat struct {
	CommentID uint     // 评论ID，来自 key 后缀
	Count     int64    // 点赞总数，comment:like:count:{id} 的值
	UserCount int      // 点赞用户数，users 集合的基数
	Users     []string // 点过赞的用户ID
}

// 测试环境连接参数，与 config.dev.yaml 保持一致
const (
	testRedisAddr     = "localhost:6379"
	testRedisPassword = "redis123456"
	testRedisDB       = 1
)

// TestGetAllCommentLikeCache 获取所有评论点赞缓存：评论ID -> 点赞数
func TestGetAllCommentLikeCache(t *testing.T) {
	ctx := context.Background()

	rdb := redis.NewClient(&redis.Options{
		Addr:     testRedisAddr,
		Password: testRedisPassword,
		DB:       testRedisDB,
	})
	defer rdb.Close()

	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis 连接失败: %v", err)
	}
	t.Logf("redis 连接成功: %s db=%d", testRedisAddr, testRedisDB)

	stats, err := getAllCommentLikeStats(ctx, rdb)
	if err != nil {
		t.Fatalf("获取评论点赞缓存失败: %v", err)
	}
	if len(stats) == 0 {
		t.Log("没有找到任何评论点赞缓存")
		return
	}

	fmt.Printf("%-10s %-8s %-10s %s\n", "评论ID", "点赞数", "点赞人数", "备注")
	fmt.Println(strings.Repeat("-", 48))
	for _, s := range stats {
		note := ""
		if s.Count != int64(s.UserCount) {
			note = "count 与 users 集合不一致"
		}
		fmt.Printf("%-10d %-8d %-10d %s\n", s.CommentID, s.Count, s.UserCount, note)
	}
	fmt.Printf("\n共 %d 条评论点赞缓存\n", len(stats))
}

// getAllCommentLikeStats 用 SCAN 扫出所有 comment:like:count 的 key，
// 解析出评论ID，再批量读取点赞数和点赞用户集合
func getAllCommentLikeStats(ctx context.Context, rdb *redis.Client) ([]CommentLikeStat, error) {
	// bokee:comment:like:count:*
	countKeys, err := scanKeys(ctx, rdb, BuildKey("comment:like:count", "*"))
	if err != nil {
		return nil, fmt.Errorf("扫描点赞数 key 失败: %w", err)
	}
	if len(countKeys) == 0 {
		return nil, nil
	}

	// 记录「评论ID -> 实际命中的 count key」，后面按原样拼 users key，兼容 count:1 / count1 两种写法
	keyByID := make(map[uint]string, len(countKeys))
	ids := make([]uint, 0, len(countKeys))
	for _, key := range countKeys {
		id, ok := parseCommentID(key)
		if !ok {
			continue
		}
		keyByID[id] = key
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	// 一次 pipeline 拿完所有评论的点赞数与点赞用户，避免 N 次往返
	pipe := rdb.Pipeline()
	countCmds := make(map[uint]*redis.StringCmd, len(ids))
	userCmds := make(map[uint]*redis.StringSliceCmd, len(ids))
	for _, id := range ids {
		countKey := keyByID[id]
		countCmds[id] = pipe.Get(ctx, countKey)
		userCmds[id] = pipe.SMembers(ctx, usersKeyOf(countKey))
	}
	// 某个 key 不存在时 Exec 会返回 redis.Nil，这里不算错误
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("批量读取点赞缓存失败: %w", err)
	}

	stats := make([]CommentLikeStat, 0, len(ids))
	for _, id := range ids {
		stat := CommentLikeStat{CommentID: id}

		if val, err := countCmds[id].Result(); err == nil {
			stat.Count, _ = strconv.ParseInt(val, 10, 64)
		} else if !errors.Is(err, redis.Nil) {
			return nil, fmt.Errorf("读取评论 %d 点赞数失败: %w", id, err)
		}

		if users, err := userCmds[id].Result(); err == nil {
			stat.Users = users
		} else if !errors.Is(err, redis.Nil) {
			return nil, fmt.Errorf("读取评论 %d 点赞用户失败: %w", id, err)
		}
		stat.UserCount = len(stat.Users)

		stats = append(stats, stat)
	}
	return stats, nil
}

// scanKeys 用 SCAN 增量遍历匹配的 key，避免 KEYS 阻塞实例
func scanKeys(ctx context.Context, rdb *redis.Client, pattern string) ([]string, error) {
	var (
		cursor uint64
		keys   []string
	)
	for {
		batch, next, err := rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, err
		}
		keys = append(keys, batch...)
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return keys, nil
}

// parseCommentID 从 bokee:comment:like:count:{id} 中解析出评论ID
func parseCommentID(key string) (uint, bool) {
	idx := strings.LastIndex(key, "count")
	if idx < 0 {
		return 0, false
	}
	raw := strings.TrimLeft(key[idx+len("count"):], ":")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return uint(id), true
}

// usersKeyOf 由 count key 推导出同一条评论的 users 集合 key
func usersKeyOf(countKey string) string {
	idx := strings.LastIndex(countKey, "count")
	if idx < 0 {
		return countKey
	}
	return countKey[:idx] + "users" + countKey[idx+len("count"):]
}
