package cache

import (
	"context"
	"fmt"
	"strconv"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

const invitePendingUserIdsKey = "cash:promotion:invite:pendingUserIds"
const invitePendingUserIdsTTLSeconds = 60 * 60
const InviteBatchSize = 100

var invitePendingSaddScript = redis.NewScript(`
		redis.call('SADD', KEYS[1], unpack(ARGV, 2))
		redis.call('EXPIRE', KEYS[1], ARGV[1])
		return redis.call('SCARD', KEYS[1])
	`)

var invitePendingPopScript = redis.NewScript(`
		local maxN = tonumber(ARGV[1])
		if maxN <= 0 then
			local data = redis.call('SMEMBERS', KEYS[1])
			redis.call('DEL', KEYS[1])
			return data
		end
		return redis.call('SPOP', KEYS[1], maxN)
	`)

type inviteOperator struct {
	redis.Redis
}

func newInviteOperator(rdsCli redis.Redis) *inviteOperator {
	return &inviteOperator{rdsCli}
}

func (i *inviteOperator) CollectUserId(ctx context.Context, userId int64) (int64, error) {
	raw, err := i.Redis.ScriptRunCtx(ctx, invitePendingSaddScript,
		[]string{invitePendingUserIdsKey},
		strconv.Itoa(invitePendingUserIdsTTLSeconds),
		strconv.FormatInt(userId, 10))
	if err != nil {
		return 0, err
	}
	size, _ := raw.(int64)
	return size, nil
}

func (i *inviteOperator) PopUserIds(ctx context.Context, max int) ([]int64, error) {
	raw, err := i.Redis.ScriptRunCtx(ctx, invitePendingPopScript,
		[]string{invitePendingUserIdsKey},
		strconv.Itoa(max))
	if err != nil {
		return nil, err
	}
	rawSlice, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("invite cache PopUserIds unexpected type: %T", raw)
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
