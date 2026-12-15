package redisx

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"bokee/global"

	"github.com/redis/go-redis/v9"
)

const (
	KeyPrefix   = "bokee"     // Key统一前缀
	ErrPrefix   = "redis: "   // 错误统一前缀
	emptyMarker = "__EMPTY__" // 空值缓存标记（防止缓存穿透）
)

// getClient 安全获取Redis客户端
func getClient() *redis.Client {
	if global.Redis == nil {
		panic("Redis 未初始化，请先调用 initRedis()")
	}
	return global.Redis
}

// minDuration 取最小时长
func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

// BuildKey 生成带命名空间的 Key
func BuildKey(parts ...string) string {
	var validParts []string
	validParts = append(validParts, KeyPrefix)
	for _, p := range parts {
		if p != "" {
			validParts = append(validParts, p)
		}
	}
	return strings.Join(validParts, ":")
}

// Exists 检查给定的 Key 是否存在于 Redis 中
func Exists(ctx context.Context, key string) (bool, error) {
	n, err := getClient().Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf(ErrPrefix+"Exists failed: %w", err)
	}
	return n > 0, nil
}

// Get 从 Redis 读取指定 Key 的字符串值
func Get(ctx context.Context, key string) (string, error) {
	val, err := getClient().Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf(ErrPrefix+"Get failed: %w", err)
	}
	return val, nil
}

// Set 向 Redis 写入键值对并设置过期时间
func Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	if err := getClient().Set(ctx, key, value, expiration).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"Set failed: %w", err)
	}
	return nil
}

// SetNX 仅当 Key 不存在时写入并设置过期时间，返回是否写入成功（用于限流 / 去重 / 简单分布式锁）
func SetNX(ctx context.Context, key string, value interface{}, expiration time.Duration) (bool, error) {
	ok, err := getClient().SetNX(ctx, key, value, expiration).Result()
	if err != nil {
		return false, fmt.Errorf(ErrPrefix+"SetNX failed: %w", err)
	}
	return ok, nil
}

// Delete 从 Redis 中批量删除一个或多个 Key
func Delete(ctx context.Context, keys ...string) error {
	if err := getClient().Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"Del failed: %w", err)
	}
	return nil
}

// TTL 获取指定 Key 的剩余生存时间（TTL）
func TTL(ctx context.Context, key string) (time.Duration, error) {
	d, err := getClient().TTL(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"TTL failed: %w", err)
	}
	return d, nil
}

// Expire 设置指定 Key 的过期时间
func Expire(ctx context.Context, key string, expiration time.Duration) error {
	if err := getClient().Expire(ctx, key, expiration).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"Expire failed: %w", err)
	}
	return nil
}

// Incr 对指定 Key 的数值执行加 1 操作并返回递增后的结果
func Incr(ctx context.Context, key string) (int64, error) {
	n, err := getClient().Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"Incr failed: %w", err)
	}
	return n, nil
}

// IncrBy 对指定 Key 的数值加 n，n 为负数时为减
func IncrBy(ctx context.Context, key string, n int64) (int64, error) {
	val, err := getClient().IncrBy(ctx, key, n).Result()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"IncrBy failed: %w", err)
	}
	return val, nil
}

// SAdd 向指定 Set 添加成员，返回实际新增的数量（成员已存在时返回 0）
func SAdd(ctx context.Context, key string, members ...interface{}) (int64, error) {
	n, err := getClient().SAdd(ctx, key, members...).Result()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"SAdd failed: %w", err)
	}
	return n, nil
}

// SRem 从指定 Set 移除成员，返回实际移除的数量（成员不存在时返回 0）
func SRem(ctx context.Context, key string, members ...interface{}) (int64, error) {
	n, err := getClient().SRem(ctx, key, members...).Result()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"SRem failed: %w", err)
	}
	return n, nil
}

// EvalInt 执行 Lua 脚本并返回整型结果，用于需要「判断 + 计数 + 设过期」原子完成的场景（如限流）
func EvalInt(ctx context.Context, script string, keys []string, args ...interface{}) (int64, error) {
	n, err := getClient().Eval(ctx, script, keys, args...).Int64()
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"Eval failed: %w", err)
	}
	return n, nil
}

// GetJSON 从 Redis 获取 JSON 字符串并反序列化填入 dest 结构体/指针
func GetJSON(ctx context.Context, key string, dest interface{}) error {
	data, err := getClient().Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(ErrPrefix+"GetJSON failed: %w", err)
	}
	// 命中空值标记，视为无数据
	if string(data) == emptyMarker {
		return nil
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf(ErrPrefix+"Unmarshal failed: %w", err)
	}
	return nil
}

// SetJSON 将任意 Go 结构体/变量序列化为 JSON 字符串后写入 Redis
func SetJSON(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf(ErrPrefix+"Marshal failed: %w", err)
	}
	if err := getClient().Set(ctx, key, data, expiration).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"SetJSON failed: %w", err)
	}
	return nil
}

// tokenBlacklistKey 生成 Token 在 Redis 中的黑名单 Key（使用 SHA-256 哈希防超长及暴露敏感信息）
func tokenBlacklistKey(tokenString string) string {
	h := sha256.Sum256([]byte(tokenString))
	return BuildKey("token", "blacklist", fmt.Sprintf("%x", h))
}

// BlacklistToken 将指定的 Token 加入 Redis 黑名单，TTL 通常设置为该 Token 的剩余有效时长
func BlacklistToken(ctx context.Context, tokenString string, ttl time.Duration) error {
	key := tokenBlacklistKey(tokenString)
	if err := getClient().Set(ctx, key, "1", ttl).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"BlacklistToken failed: %w", err)
	}
	return nil
}

// IsTokenBlacklisted 检查指定 Token 是否存在于黑名单中
func IsTokenBlacklisted(ctx context.Context, tokenString string) (bool, error) {
	key := tokenBlacklistKey(tokenString)
	n, err := getClient().Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf(ErrPrefix+"IsTokenBlacklisted failed: %w", err)
	}
	return n > 0, nil
}

// userTokenEpochKey 生成「用户级令牌失效水位」Key。
// 与单 Token 黑名单不同，这里存的不是某一条 Token，而是「该用户此时间点之前签发的 Token 全部作废」，
// 因此无需枚举对方设备上的 Token 也能一次性拉黑全部会话（改密码 / 强制下线场景）。
func userTokenEpochKey(userID uint) string {
	return BuildKey("token", "user_epoch", fmt.Sprintf("%d", userID))
}

// InvalidateUserTokens 让指定用户当前已签发的全部 Token 立即失效。
// 实现方式：写入当前 Unix 秒作为失效水位，并保留到所有在途 Token 自然过期为止（ttl 取 JWT 有效期 + 余量）。
func InvalidateUserTokens(ctx context.Context, userID uint, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	key := userTokenEpochKey(userID)
	if err := getClient().Set(ctx, key, time.Now().Unix(), ttl).Err(); err != nil {
		return fmt.Errorf(ErrPrefix+"InvalidateUserTokens failed: %w", err)
	}
	return nil
}

// UserTokenEpoch 读取用户的令牌失效水位（Unix 秒），未设置时返回 0
func UserTokenEpoch(ctx context.Context, userID uint) (int64, error) {
	epoch, err := getClient().Get(ctx, userTokenEpochKey(userID)).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf(ErrPrefix+"UserTokenEpoch failed: %w", err)
	}
	return epoch, nil
}

// IsTokenBlocked 一次 round-trip 内完成两重校验：
// 1) 单 Token 黑名单（登出）；2) 用户级失效水位（改密码 / 强制下线，签发时间早于水位即视为已拉黑）。
// issuedAt 为 Token 的签发时间，缺失时按「早于任何水位」处理，即判为已失效。
func IsTokenBlocked(ctx context.Context, tokenString string, userID uint, issuedAt *time.Time) (bool, error) {
	client := getClient()
	pipe := client.Pipeline()
	blockedCmd := pipe.Exists(ctx, tokenBlacklistKey(tokenString))
	epochCmd := pipe.Get(ctx, userTokenEpochKey(userID))
	// Get 未命中会返回 redis.Nil，属于正常结果，不能当作失败
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return false, fmt.Errorf(ErrPrefix+"IsTokenBlocked failed: %w", err)
	}

	if blockedCmd.Val() > 0 {
		return true, nil
	}

	epoch, err := epochCmd.Int64()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf(ErrPrefix+"IsTokenBlocked epoch failed: %w", err)
	}

	if issuedAt == nil {
		return true, nil
	}
	return issuedAt.Unix() < epoch, nil
}

// ScanKeys 批量获取所有匹配的 Key（内部自动处理游标，直到遍历完成）
func ScanKeys(ctx context.Context, pattern string) ([]string, error) {
	client := getClient()
	var allKeys []string
	var cursor uint64
	count := int64(100) // 每次 SCAN 建议获取的数量

	for {
		var keys []string
		var err error

		keys, cursor, err = client.Scan(ctx, cursor, pattern, count).Result()
		if err != nil {
			return nil, fmt.Errorf(ErrPrefix+"Scan failed: %w", err)
		}

		allKeys = append(allKeys, keys...)

		// cursor 为 0 表示遍历结束
		if cursor == 0 {
			break
		}
	}

	return allKeys, nil
}

// ScanKeyValues 批量获取所有匹配的 Key 及其对应的 String Value
// 适用于获取类似 bokee:comment:like:count:* 这种 String 类型的缓存
func ScanKeyValues(ctx context.Context, pattern string) (map[string]string, error) {
	keys, err := ScanKeys(ctx, pattern)
	if err != nil {
		return nil, err
	}

	if len(keys) == 0 {
		return make(map[string]string), nil
	}

	client := getClient()
	result := make(map[string]string, len(keys))

	// 分批 MGet，防止 key 太多导致单次网络包过大或 Redis 阻塞
	batchSize := 1000
	for i := 0; i < len(keys); i += batchSize {
		end := i + batchSize
		if end > len(keys) {
			end = len(keys)
		}

		vals, err := client.MGet(ctx, keys[i:end]...).Result()
		if err != nil {
			return nil, fmt.Errorf(ErrPrefix+"MGet failed in ScanKeyValues: %w", err)
		}

		for j, key := range keys[i:end] {
			if vals[j] != nil {
				// 将 interface{} 转换为 string
				result[key] = fmt.Sprintf("%v", vals[j])
			}
		}
	}

	return result, nil
}
