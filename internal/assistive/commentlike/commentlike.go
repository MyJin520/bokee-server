package commentlike

import (
	"context"
	"fmt"
	"strconv"

	"bokee/global"
	"bokee/pkg/redisx"

	"github.com/redis/go-redis/v9"
)

const changeScript = `
local changed
if ARGV[1] == 'like' then
  changed = redis.call('SADD', KEYS[1], ARGV[2])
else
  changed = redis.call('SREM', KEYS[1], ARGV[2])
end
local count = redis.call('SCARD', KEYS[1])
if changed == 1 then
  redis.call('SET', KEYS[2], count)
  redis.call('SET', KEYS[3], ARGV[3])
end
return count
`

const clearScript = `
local marker = redis.call('GET', KEYS[2]) or ''
if marker == ARGV[1] and redis.call('GET', KEYS[1]) == ARGV[2] then
  redis.call('DEL', KEYS[1], KEYS[2])
  return 1
end
return 0
`

func CountKey(id uint) string {
	return redisx.BuildKey("comment", "like", "count", strconv.FormatUint(uint64(id), 10))
}
func DirtyKey(id uint) string {
	return redisx.BuildKey("comment", "like", "dirty", strconv.FormatUint(uint64(id), 10))
}
func UsersKey(id uint) string {
	return redisx.BuildKey("comment", "like", "users", strconv.FormatUint(uint64(id), 10))
}

// Change atomically updates the membership, count and change marker.
func Change(ctx context.Context, id, userID uint, action, token string) (int64, error) {
	count, err := global.Redis.Eval(ctx, changeScript,
		[]string{UsersKey(id), CountKey(id), DirtyKey(id)}, action, userID, token).Int64()
	if err != nil {
		return 0, fmt.Errorf("更新评论点赞缓存: %w", err)
	}
	return count, nil
}

// LikedByMany 批量判断 userID 是否点赞过给定的评论，返回 commentID -> 是否已点赞。
func LikedByMany(ctx context.Context, userID uint, ids []uint) (map[uint]bool, error) {
	result := make(map[uint]bool, len(ids))
	if userID == 0 || len(ids) == 0 {
		return result, nil
	}

	pipe := global.Redis.Pipeline()
	cmds := make([]*redis.BoolCmd, 0, len(ids))
	for _, id := range ids {
		cmds = append(cmds, pipe.SIsMember(ctx, UsersKey(id), userID))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("批量查询评论点赞状态: %w", err)
	}
	for i, id := range ids {
		result[id] = cmds[i].Val()
	}
	return result, nil
}

// Clear removes a committed snapshot only if no new write has arrived.
func Clear(ctx context.Context, id uint, token, count string) error {
	if err := global.Redis.Eval(ctx, clearScript, []string{CountKey(id), DirtyKey(id)}, token, count).Err(); err != nil {
		return fmt.Errorf("清理评论点赞缓存: %w", err)
	}
	return nil
}
