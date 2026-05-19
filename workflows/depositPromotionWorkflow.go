package workflows

import (
	"context"
	"fmt"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/types/promotion"
	pUtils "git.168tzi.com/cash/promotion/utils"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	DepositPromotionWorkflowTaskQueue = "deposit-promotion-workflow"
)

func DepositPromotionWorkflow(ctx workflow.Context, order mqMsg.DepositOrder) (string, error) {
	retryPolicy := &temporal.RetryPolicy{
		InitialInterval:        time.Second,
		BackoffCoefficient:     2.0,
		MaximumInterval:        600 * time.Second,
		MaximumAttempts:        10,
		NonRetryableErrorTypes: []string{},
	}

	options := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         retryPolicy,
	}

	ctx = workflow.WithActivityOptions(ctx, options)
	traceId := GetDepositPromotionTraceId(order.UserId, order.CreateTime, order.Currency)
	traceCtx := GetTraceCtxFromTraceId(traceId)
	logx.WithContext(traceCtx).Infof("DepositPromotionWorkflow start")

	var user *users.User
	err := workflow.ExecuteActivity(ctx, GetUserActivity, order.UserId).Get(ctx, &user)
	if err != nil {
		return "", err
	}
	f := func() (string, error) {
		req := &cashFlow.GrantPromotionRequest{
			MerchantUniqueOrderId: order.MerchantUniqueOrderId,
			Currency:              order.Currency,
			UserId:                order.UserId,
			PromotionList:         nil, // 代理用户的充值不会触发活动奖励，但仍然需要回调cashflow去完成订单
			CompanyId:             order.CompanyId,
		}

		var grantResp *cashFlow.GrantPromotionResponse

		err = workflow.ExecuteActivity(ctx, GrantPromotionBonusActivity, req).Get(ctx, &grantResp)
		if err != nil {
			return "", err
		}

		return "", nil
	}
	if user.UserType == int32(users.UserType_UserTypeAgent) {
		if _, err := f(); err != nil {
			return "", err
		}
		return "agent user, skipping promotion and callback cashflow done", nil
	}

	if user.UserType != int32(users.UserType_UserTypeMember) {
		return "User is not a member, skipping promotion", nil
	}

	var userBankType []string
	err = workflow.ExecuteActivity(ctx, GetUserBankTypeActivity, order.UserId, order.CompanyId).Get(ctx, &userBankType)
	if err != nil {
		return "", err
	}
	var promotions []model.Promotion
	err = workflow.ExecuteActivity(ctx, ListAvailableDepositPromotionActivity, user, &order).Get(ctx, &promotions)
	if err != nil {
		return "", err
	}
	tProms := validPromotionByUserBankType(userBankType, ToParentPromotionSlice(promotions))
	if len(tProms) == 0 {
		if _, err := f(); err != nil {
			return "", err
		}
		return "no promotion fit user bank type, skipping promotion and callback cash flow done", nil
	}
	tProms = validPromotionByUserMemberType(getUserMemberType(user), tProms)
	if len(tProms) == 0 {
		if _, err := f(); err != nil {
			return "", err
		}
		return "no promotion fit user member type, skipping promotion and callback cash flow done", nil
	}

	promotions = ToConcreteSlice[model.Promotion](tProms)
	var companyBasicInfo *system.CompanyBasicInfo
	err = workflow.ExecuteActivity(ctx, GetCompanyBasicInfoActivity, user.CompanyId).Get(ctx, &companyBasicInfo)
	if err != nil {
		return "", err
	}
	timezone := "UTC"
	orderPrefix := ""
	if companyBasicInfo != nil {
		timezone = companyBasicInfo.Timezone
		orderPrefix = companyBasicInfo.OrderPrefix
	}

	var resp *cashFlow.GrantPromotionResponse
	err = workflow.ExecuteActivity(ctx, ApplyEligiblePromotionsActivity, traceId, user, timezone, orderPrefix, &order, promotions).Get(ctx, &resp)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("deposit promotion for user(%d), order(%d) success", user.Id, order.Id), nil
}

// ListAvailableDepositPromotionActivity 获取用户的充值订单在时间维度上能够匹配的充值活动和首充活动
func ListAvailableDepositPromotionActivity(ctx context.Context, user *users.User, order *mqMsg.DepositOrder) ([]model.Promotion, error) {
	promotions, _, err := svcCtx.Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(user.CompanyId),
		db.EventTimeScope(order.CreateTime),
		db.DisabledScope(false),
		db.PromotionKeyInScope([]int32{int32(promotion.PromotionType_PromotionTypeDeposit), int32(promotion.PromotionType_PromotionTypeFirstDeposit)}))
	if err != nil {
		return nil, err
	}

	promotionSorter(promotions).Sort()

	return promotions, nil
}

// ApplyEligiblePromotionsActivity 完成 lock + processPromotion + grantRewards 的整段：
// grantRewards 内做"insert(status=0) → gRPC → tx2/tx3"状态机，gRPC 失败时已在内部走 compensate 软删
// activity 整体失败由 Temporal 重试，重试时 grantRewards tx1 的 catch_dup 会复用既有 status=1 行
func ApplyEligiblePromotionsActivity(ctx context.Context, traceId string, user *users.User, timezone, orderPrefix string, order *mqMsg.DepositOrder, promotions []model.Promotion) (*cashFlow.GrantPromotionResponse, error) {
	traceCtx := GetTraceCtxFromTraceId(traceId)

	var rewards []PromotionReward
	var locks []*redis.RedisLock
	defer func() {
		for _, l := range locks {
			pUtils.Unlock(traceCtx, l)
		}
	}()

	for _, promo := range promotions {
		lock, err := acquireLockIfNeeded(traceCtx, &promo, user.Id)
		if err != nil {
			return nil, err
		}
		if lock != nil {
			locks = append(locks, lock)
		}
		// 找出该订单与该活动所能达成的奖励信息
		reward, err := processPromotion(traceCtx, &promo, user, order, timezone)
		if err != nil {
			return nil, err
		}
		// 未触发奖励则跳过
		if reward == nil {
			logx.WithContext(traceCtx).Infof("promotion %d not triggered", promo.Id)
			continue
		}
		rewards = append(rewards, *reward)
		// 如果是游戏活动，则只触发一次，并且标记合并订单金额
		if promo.Mode == promotion.PromotionMode_PromotionModeGame {
			logx.WithContext(traceCtx).Infof("game promotion %d triggered, skip other promotions", promo.Id)
			rewards = []PromotionReward{*reward}
			// 如果是主动参与、游戏活动、充值送，则自动退出
			if promo.Join == promotion.PromotionJoinType_PromotionJoinTypeManual && promo.Key == int32(promotion.PromotionType_PromotionTypeDeposit) {
				// 退出活动，退出失败不做处理
				lg := logic.NewQuitPromotionLogic(ctx, svcCtx)
				lg.SetLocked(true) // logic层有AcquireLockIfNeeded逻辑，但是该for循环一开始就获取了锁，此处避免重复获取锁获取不到的问题，通过该方式标记
				quit, err := lg.QuitPromotion(&promotion.QuitPromotionRequest{UserId: user.Id, PromotionId: promo.Id})
				if err != nil {
					logx.WithContext(traceCtx).Errorf("quit promotion error: %v", err)
				} else if quit.BaseResp.Code != svcErr.Success {
					logx.WithContext(traceCtx).Errorf("quit promotion failed: %s", quit.BaseResp.Message)
				} else {
					logx.WithContext(traceCtx).Infof("quit promotion success: userId: %d, promId: %d", user.Id, promo.Id)
				}
			}
			break
		}
	}

	logx.WithContext(traceCtx).Infof("rewards: %+v for order: %d", rewards, order.Id)

	return grantRewards(traceCtx, rewards, order, timezone, orderPrefix)
}
