package cache

import (
	"context"
	"fmt"
	"strconv"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

// invitePendingUserIdsKey 触发标记式更新使用的 redis set。
// 充值 / 流水 topic 命中后把 invitee 的 userId SADD 进来，
// invitePromotion 定时任务一次性原子读取并清空该 set，仅处理这些被触发过的用户，
// 替代原来"5 分钟全表扫一遍 user_invitation_stat + 给每个 invitee 调 RPC"的方式。
const invitePendingUserIdsKey = "cash:promotion:invite:pendingUserIds"

// invitePendingUserIdsTTLSeconds 每次写入都续命的滑动窗口 TTL。
// 取 1 小时（12 倍 cron 周期）：scheduler 短时间故障可以覆盖，
// 但如果 scheduler 长时间挂掉，redis 不会被无界增长拖到 OOM。
// 丢失这些标记是安全的：DB 上的 disbursed / invitee_disbursed 才是"是否已发奖"的真源，
// 最坏情况下，丢失的 userId 会在下一次充值 / 流水事件时被重新标记。
const invitePendingUserIdsTTLSeconds = 60 * 60

// invitePendingSaddScript SADD + EXPIRE 原子化，避免 PopAllUserIds 的 DEL
// 夹在两步之间导致 EXPIRE 落在一个空 key 上而失效。
var invitePendingSaddScript = redis.NewScript(`
		redis.call('SADD', KEYS[1], unpack(ARGV, 2))
		redis.call('EXPIRE', KEYS[1], ARGV[1])
		return 1
	`)

type inviteOperator struct {
	redis.Redis
}

func newInviteOperator(rdsCli redis.Redis) *inviteOperator {
	return &inviteOperator{rdsCli}
}

// CollectUserId 把发生充值 / 流水变化的 userId 加入 invite 待处理队列。
// 同一个 userId 重复 SADD 是幂等的 -- DB 上的 disbursed / invitee_disbursed 才是
// "是否已发奖"的真源，redis 这里只是"哪些人需要被重新评估一下"的标记。
func (i *inviteOperator) CollectUserId(ctx context.Context, userId int64) error {
	_, err := i.Redis.ScriptRunCtx(ctx, invitePendingSaddScript,
		[]string{invitePendingUserIdsKey},
		strconv.Itoa(invitePendingUserIdsTTLSeconds),
		strconv.FormatInt(userId, 10))
	return err
}

// PopAllUserIds 通过 lua 原子读取并清空待处理队列。
// 在 SMEMBERS 与 DEL 之间被 SADD 进来的新 userId 不会丢，
// 它们落进的是 DEL 之后重新创建的同名 set，下一轮 cron 会处理。
func (i *inviteOperator) PopAllUserIds(ctx context.Context) ([]int64, error) {
	script := redis.NewScript(`
		local data = redis.call('SMEMBERS', KEYS[1])
		redis.call('DEL', KEYS[1])
		return data
	`)
	raw, err := i.Redis.ScriptRunCtx(ctx, script, []string{invitePendingUserIdsKey})
	if err != nil {
		return nil, err
	}
	rawSlice, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("invite cache PopAllUserIds unexpected type: %T", raw)
	}
	userIds := make([]int64, 0, len(rawSlice))
	for _, v := range rawSlice {
		s, _ := v.(string)
		id, parseErr := strconv.ParseInt(s, 10, 64)
		if parseErr != nil {
			continue
		}
		userIds = append(userIds, id)
	}
	return userIds, nil
}

// ReAddUserIds 处理失败时把对应 userId 重新塞回待处理队列，等待下一轮 cron 重试。
// 注意 DB 的 disbursed 标记仍然是"是否已发奖"的最终防线，所以重复入队是安全的。
func (i *inviteOperator) ReAddUserIds(ctx context.Context, userIds []int64) error {
	if len(userIds) == 0 {
		return nil
	}
	args := make([]any, 0, len(userIds)+1)
	args = append(args, strconv.Itoa(invitePendingUserIdsTTLSeconds))
	for _, id := range userIds {
		args = append(args, strconv.FormatInt(id, 10))
	}
	_, err := i.Redis.ScriptRunCtx(ctx, invitePendingSaddScript,
		[]string{invitePendingUserIdsKey}, args...)
	return err
}
