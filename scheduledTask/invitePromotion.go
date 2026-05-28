package scheduledTask

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	kafkaPlugin "git.168tzi.com/cash/common/plugin/mq/kafka"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/cache"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	putils "git.168tzi.com/cash/promotion/utils"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"gorm.io/datatypes"
)

type invitePromotion struct {
	svcCtx      *svc.ServiceContext
	kafkaBroker broker.Broker
}

const inviteMaxBatchesPerRun = 20

func (t *invitePromotion) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	for batchIdx := 0; batchIdx < inviteMaxBatchesPerRun; batchIdx++ {
		pendingUserIds, err := t.svcCtx.Cache.InviteCache().PopUserIds(ctx, cache.InviteBatchSize)
		if err != nil {
			logx.WithContext(ctx).Errorf("invitePromotion PopUserIds err(%+v)", err)
			return
		}
		if len(pendingUserIds) == 0 {
			if batchIdx == 0 {
				logx.WithContext(ctx).Infof("invitePromotion no pending userIds, skip this round")
			}
			return
		}
		logx.WithContext(ctx).Infof("invitePromotion batch %d processing %d pending invitee userIds", batchIdx, len(pendingUserIds))
		t.processBatch(ctx, pendingUserIds)
	}
	logx.WithContext(ctx).Infof("invitePromotion reached inviteMaxBatchesPerRun(%d), remaining userIds will be processed in the next wake/cron tick", inviteMaxBatchesPerRun)
}

func (t *invitePromotion) processBatch(ctx context.Context, pendingUserIds []int64) {
	retryUserIds := make(map[int64]struct{})

	proms := t.fetchInvitePromotions(ctx)
	for _, p := range proms {
		t.executePromotion(ctx, &p, pendingUserIds, retryUserIds)
	}

	if len(retryUserIds) == 0 {
		return
	}
	retry := make([]int64, 0, len(retryUserIds))
	for id := range retryUserIds {
		retry = append(retry, id)
	}
	if rErr := t.svcCtx.Cache.InviteCache().ReAddUserIds(ctx, retry); rErr != nil {
		logx.WithContext(ctx).Errorf("invitePromotion ReAddUserIds %d ids err(%+v)", len(retry), rErr)
	}
}

func (t *invitePromotion) fetchInvitePromotions(ctx context.Context) []model.InvitePromotion {
	start, end := time.Now().Add(-time.Hour*24), time.Now()
	proms, _, err := t.svcCtx.Dao.UserInvitePromotionDao().List(ctx, db.PromotionFilterScope(
		db.PromotionEventOverlapScope(start.UnixMilli(), end.UnixMilli()),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
		db.DisabledScope(false),
	))
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion getInvitePromotions error! err(%+v)", err)
		return nil
	}

	return proms
}

type inviterInvites map[int64][]model.UserInvitationStat

func (t *invitePromotion) executePromotion(ctx context.Context, prom *model.InvitePromotion, pendingUserIds []int64, retryUserIds map[int64]struct{}) {
	t.executeInviterPromotion(ctx, prom, pendingUserIds, retryUserIds)
	t.executeInviteePromotion(ctx, prom, pendingUserIds, retryUserIds)
}

func (t *invitePromotion) executeInviteePromotion(ctx context.Context, prom *model.InvitePromotion, pendingUserIds []int64, retryUserIds map[int64]struct{}) {
	if !prom.InvitePromotionCustom.IsInviteePromotionOn {
		return
	}
	inviteList, _, err := t.svcCtx.Dao.UserInvitationStatsDao().List(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatInviteeDisbursedScope(false),
		db.InviteStatInviteeIdsScope(pendingUserIds))
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion executeInviteePromotion processPromotion error! err(%+v)", err)
		return
	}

	logx.WithContext(ctx).Infof("invitePromotion executeInviteePromotion %d invitees with promotionId(%d)", len(inviteList), prom.PromotionId)
	// 本轮没有需要评估的被邀请人就直接返回，避免空跑 system RPC / 批量校验。
	if len(inviteList) == 0 {
		return
	}

	conditionCurrencyMap := make(map[string]model.InvitePromotionCustomCurrency)
	for _, info := range prom.InvitePromotionCustom.CurrencyAmountInfoList {
		conditionCurrencyMap[info.Currency] = info
	}

	orderPrefix, timezone, infoErr := t.getInvitePromotionOrderInfo(ctx, prom.Promotion.CompanyId)
	if infoErr != nil {
		logx.WithContext(ctx).Errorf("invitePromotion executeInviteePromotion getInvitePromotionOrderInfo error! err(%+v)", infoErr)
		for _, invite := range inviteList {
			retryUserIds[invite.InviteeId] = struct{}{}
		}
		return
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	// 先一次性把本轮所有 (invitee, currency) 的判定参数构造好，
	// 之后通过 batchValidateUserInviteCondition 用一对批量 RPC 拿到全部充值/下注 sum，
	// 避免对每个 (invitee, currency) 都发一次 SumAmountForUserDeposit + SumValidBetAmount。
	type inviteParams struct {
		invite model.UserInvitationStat
		params []*inviteConditionParam
	}
	inviteeBatch := make([]inviteParams, 0, len(inviteList))
	allParams := make([]*inviteConditionParam, 0, len(inviteList)*len(prom.Promotion.CurrencyCode))
	for _, invite := range inviteList {
		registerDay := time.UnixMilli(invite.InviteeRegisterTime).In(loc)
		registerDayMidnight := utils.TruncateToDayByTimezone(registerDay)
		duration := time.Hour * 24 * time.Duration(prom.InvitePromotionCustom.DateRangeLimit)
		end := registerDayMidnight.Add(duration)
		params := make([]*inviteConditionParam, 0, len(prom.Promotion.CurrencyCode))
		for _, currency := range prom.Promotion.CurrencyCode {
			cc, ok := conditionCurrencyMap[currency]
			if !ok {
				logx.WithContext(ctx).Errorf("invitePromotion executeInviteePromotion skip currency(%s) not in InvitePromotionCustom.CurrencyAmountInfoList promotionId(%d) inviteeId(%d)", currency, prom.PromotionId, invite.InviteeId)
				continue
			}
			params = append(params, &inviteConditionParam{
				InviterId:              invite.InviterId,
				InviteeId:              invite.InviteeId,
				RecipientId:            invite.InviteeId,
				TimeStart:              invite.InviteeRegisterTime,
				TimeEnd:                end.UnixMilli(),
				DepositAmountThreshold: cc.DepositAmountThreshold,
				BetAmountThreshold:     cc.BetAmountThreshold,
				RewardAmount:           cc.RewardAmount,
				CurrencyCode:           currency,
				PromotionId:            prom.PromotionId,
				ConditionId:            cc.Id,
				ConditionCurrencyId:    cc.Id,
				InvitePromotion:        prom,
				CompanyId:              prom.Promotion.CompanyId,
				Source:                 promEnum.PromotionAwardSourceInvitee,
			})
		}
		inviteeBatch = append(inviteeBatch, inviteParams{invite: invite, params: params})
		allParams = append(allParams, params...)
	}

	meetMap, err := t.batchValidateUserInviteCondition(ctx, allParams)
	if err != nil {
		// 批量 RPC 失败时无法判定任何一个 invitee，全量回收等待下一轮 cron 重试。
		logx.WithContext(ctx).Errorf("invitePromotion batchValidateUserInviteCondition error! err(%+v)", err)
		for _, invite := range inviteList {
			retryUserIds[invite.InviteeId] = struct{}{}
		}
		return
	}

	// 收集本轮所有“满足条件”的 (invite, param) → reward item，等下面统一批量入库 + kafka 发布。
	// 注意：即使一个 invitee 一条 currency 都没满足，也要把它带进 successResults，
	// 这样下面才能跟旧逻辑一致地把 invitee_disbursed 翻成 true（无奖也算这一轮已处理）。
	type inviteeResult struct {
		invite model.UserInvitationStat
		items  []inviteRewardItem
	}
	results := make([]inviteeResult, 0, len(inviteeBatch))
	rewardCount := 0
	for _, ip := range inviteeBatch {
		res := inviteeResult{invite: ip.invite}
		for _, p := range ip.params {
			if !meetMap[fulfilledTargetKey{userId: p.InviteeId, currency: p.CurrencyCode}] {
				continue
			}
			res.items = append(res.items, inviteRewardItem{Param: p})
			rewardCount++
		}
		results = append(results, res)
	}

	// orderPrefix/timezone 已在前面一次性拉到（与旧代码不同，不再在这里二次 RPC）。
	var allItems []inviteRewardItem
	if rewardCount > 0 {
		allItems = make([]inviteRewardItem, 0, rewardCount)
		for i := range results {
			for j := range results[i].items {
				results[i].items[j].Txn = t.buildInviteTransaction(results[i].items[j].Param, orderPrefix, timezone)
				allItems = append(allItems, results[i].items[j])
			}
		}
	}

	failedKeys, err := t.batchApplyPromotionRewards(ctx, allItems)
	if err != nil {
		// 批量入库整体失败：奖励一笔都没发出去，全部 invitee 回收重试。
		logx.WithContext(ctx).Errorf("invitePromotion executeInviteePromotion batchApplyPromotionRewards error! err(%+v)", err)
		for _, invite := range inviteList {
			retryUserIds[invite.InviteeId] = struct{}{}
		}
		return
	}

	// 任意一条 reward 的 kafka 发布失败，整个 invitee 都不翻 invitee_disbursed，下一轮 cron 重试。
	successIds := make([]int64, 0, len(results))
	successInviteeIds := make([]int64, 0, len(results))
	for _, res := range results {
		if len(res.items) == 0 {
			continue
		}
		hasError := false
		for _, item := range res.items {
			if _, bad := failedKeys[fulfilledTargetKey{userId: item.Param.InviteeId, currency: item.Param.CurrencyCode}]; bad {
				hasError = true
				break
			}
		}
		if hasError {
			retryUserIds[res.invite.InviteeId] = struct{}{}
			continue
		}
		successIds = append(successIds, res.invite.Id)
		successInviteeIds = append(successInviteeIds, res.invite.InviteeId)
	}

	if len(successIds) == 0 {
		return
	}
	if err := t.svcCtx.Dao.UserInvitationStatsDao().BatchUpdateInviteeDisbursed(ctx, successIds); err != nil {
		// 批量 UPDATE 失败时这些已发奖的 invitee 必须回收，下一轮 BatchCreateInviteTransaction 会因
		// unique key 被 OnConflict 静默吞掉、kafka 重新发布，保持幂等。
		logx.WithContext(ctx).Errorf("invitePromotion executeInviteePromotion BatchUpdateInviteeDisbursed error! err(%+v)", err)
		for _, id := range successInviteeIds {
			retryUserIds[id] = struct{}{}
		}
	}
}

func (t *invitePromotion) executeInviterPromotion(ctx context.Context, prom *model.InvitePromotion, pendingUserIds []int64, retryUserIds map[int64]struct{}) {
	// 只取这一轮被触发过的 invitee（按 invitee_id 过滤），inviter 的奖励评估以此为输入。
	inviteList, _, err := t.svcCtx.Dao.UserInvitationStatsDao().List(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatDisbursedScope(false),
		db.InviteStatInviteeIdsScope(pendingUserIds))
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion List error! err(%+v)", err)
		return
	}
	// 根据邀请人分组
	invitesByInviter := make(inviterInvites)
	for _, invite := range inviteList {
		invitesByInviter[invite.InviterId] = append(invitesByInviter[invite.InviterId], invite)
	}
	// 获取邀请人已经收到邀请奖励的人数：这是历史累计值，不能被本轮 pendingUserIds 过滤，
	// 否则 MinInvitees / MaxInvitees 的判定会失真。
	disbursedCounts, err := t.svcCtx.Dao.UserInvitationStatsDao().CountGroupByInviter(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatDisbursedScope(true))
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion CountGroupByInviter error! err(%+v)", err)
		return
	}
	logx.WithContext(ctx).Infof("invitePromotion executePromotion %d inviters with %d invitees received invite promotionId(%d)", len(invitesByInviter), len(disbursedCounts), prom.PromotionId)

	// 先按邀请人匹配 condition，收集所有 (invitee, currency) 的目标查询，
	// 一次性批量获取首次满足充值/下注目标的时间，避免每个 invite 都发 RPC。
	type pendingInvite struct {
		invite               model.UserInvitationStat
		condition            *model.InvitePromotionCondition
		conditionCurrencyMap map[string]model.InviteConditionCurrency
	}
	pendingByInviter := make(map[int64][]pendingInvite, len(invitesByInviter))
	queries := make([]fulfilledTargetQuery, 0, len(inviteList)*len(prom.Promotion.CurrencyCode))
	for inviter, invites := range invitesByInviter {
		disbursedCount := disbursedCounts[inviter]
		condition := t.lookupPromotionCondition(ctx, prom, disbursedCount)
		if condition == nil {
			continue
		}
		conditionCurrencyMap := make(map[string]model.InviteConditionCurrency)
		for _, info := range condition.CurrencyAmountInfoList {
			conditionCurrencyMap[info.Currency] = info
		}
		for _, invite := range invites {
			pendingByInviter[inviter] = append(pendingByInviter[inviter], pendingInvite{
				invite:               invite,
				condition:            condition,
				conditionCurrencyMap: conditionCurrencyMap,
			})
			for _, currency := range prom.Promotion.CurrencyCode {
				queries = append(queries, fulfilledTargetQuery{
					UserId:        invite.InviteeId,
					Currency:      currency,
					DepositTarget: conditionCurrencyMap[currency].DepositAmountThreshold.String(),
					BetTarget:     conditionCurrencyMap[currency].BetAmountThreshold.String(),
				})
			}
		}
	}

	targetsMap, err := t.batchGetFulfilledTargetAmountTime(ctx, prom.Promotion.EventStart, prom.Promotion.EventEnd, queries)
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion batchGetFulfilledTargetAmountTime error! err(%+v)", err)
		for _, invite := range inviteList {
			retryUserIds[invite.InviteeId] = struct{}{}
		}
		return
	}

	// 第一阶段：按邀请人逐条 invite 做发奖决定（MinInvitees 门控使用 disbursedCount snapshot，与旧 handleInvite 一致）。
	// 决定本身不真正写库 / 发 kafka，只把 to-do 收集到 decision 列表里，留给后面批量处理。
	noRewardInviteIds := make([]int64, 0)
	rewardItems := make([]inviteRewardItem, 0)
	rewardInviteIds := make([]int64, 0)
	rewardInviteeIds := make([]int64, 0)
	for inviter, items := range pendingByInviter {
		// 与旧 handleInvite 保持一致：MinInvitees 门控使用本轮开始时该 inviter 的历史 disbursed 数 snapshot，
		// 同一 inviter 在本轮的所有 invite 看到的都是同一个值（旧代码中 disbursedCounts[inviter]++ 实际上是死代码，
		// handleInvite 收到的是 outer 捕获的局部变量 disbursedCount，并不会随循环递增）。
		disbursedCount := disbursedCounts[inviter]
		for _, item := range items {
			invite := item.invite
			decision := t.planInviterReward(ctx, &invite, prom, item.conditionCurrencyMap, item.condition, disbursedCount, targetsMap)
			if decision == nil {
				continue
			}
			if decision.markDisbursedOnly {
				noRewardInviteIds = append(noRewardInviteIds, invite.Id)
				continue
			}
			rewardItems = append(rewardItems, inviteRewardItem{Param: decision.reward})
			rewardInviteIds = append(rewardInviteIds, invite.Id)
			rewardInviteeIds = append(rewardInviteeIds, invite.InviteeId)
		}
	}

	// 第二阶段：批量入库 + 发 kafka。仅在确实有奖要发时才打 system RPC。
	failedKeys := make(map[fulfilledTargetKey]struct{})
	if len(rewardItems) > 0 {
		orderPrefix, timezone, infoErr := t.getInvitePromotionOrderInfo(ctx, prom.Promotion.CompanyId)
		if infoErr != nil {
			logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion getInvitePromotionOrderInfo error! err(%+v)", infoErr)
			for _, id := range rewardInviteeIds {
				retryUserIds[id] = struct{}{}
			}
			// 奖励路径失败 → reward 这批不能翻 disbursed；MinInvitees 那批没奖可发，依旧继续翻位。
			rewardItems = nil
			rewardInviteIds = nil
			rewardInviteeIds = nil
		} else {
			for i := range rewardItems {
				rewardItems[i].Txn = t.buildInviteTransaction(rewardItems[i].Param, orderPrefix, timezone)
			}
			var applyErr error
			failedKeys, applyErr = t.batchApplyPromotionRewards(ctx, rewardItems)
			if applyErr != nil {
				logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion batchApplyPromotionRewards error! err(%+v)", applyErr)
				for _, id := range rewardInviteeIds {
					retryUserIds[id] = struct{}{}
				}
				rewardItems = nil
				rewardInviteIds = nil
				rewardInviteeIds = nil
			}
		}
	}

	// 第三阶段：合并“无奖也要翻 disbursed”和“发奖成功要翻 disbursed”两类 ID，统一一次 UPDATE。
	disburseIds := make([]int64, 0, len(noRewardInviteIds)+len(rewardInviteIds))
	disburseIds = append(disburseIds, noRewardInviteIds...)
	successRewardInviteeIds := make([]int64, 0, len(rewardInviteeIds))
	for i, item := range rewardItems {
		if _, bad := failedKeys[fulfilledTargetKey{userId: item.Param.InviteeId, currency: item.Param.CurrencyCode}]; bad {
			retryUserIds[rewardInviteeIds[i]] = struct{}{}
			continue
		}
		disburseIds = append(disburseIds, rewardInviteIds[i])
		successRewardInviteeIds = append(successRewardInviteeIds, rewardInviteeIds[i])
	}

	if len(disburseIds) == 0 {
		return
	}
	if err := t.svcCtx.Dao.UserInvitationStatsDao().BatchUpdateDisbursed(ctx, disburseIds); err != nil {
		// 与旧 handleInvite 行为对齐：MinInvitees 那批 update 失败只记日志（无奖，无需重试）；
		// 发奖成功但 update 失败的，必须回收重试 —— OnConflict 保证下一轮幂等不会重复发奖。
		logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion BatchUpdateDisbursed error! err(%+v)", err)
		for _, id := range successRewardInviteeIds {
			retryUserIds[id] = struct{}{}
		}
	}
}

// inviterRewardDecision 描述一次 invite 计划走向：要么仅翻 disbursed（达到完成目标但 MinInvitees 不够），
// 要么发奖 + 翻 disbursed；reward 为 nil 表示没有匹配到任何完成目标，外层视为“没动作”。
type inviterRewardDecision struct {
	markDisbursedOnly bool
	reward            *inviteConditionParam
}

// planInviterReward 把单条 invite 的发奖决策从原 handleInvite 剥离出来：纯计算 + 日志，不写库不发 kafka，
// 由 executeInviterPromotion 在第一阶段顺序调用，第二阶段统一批量入库/发 kafka/UPDATE。
func (t *invitePromotion) planInviterReward(ctx context.Context, invite *model.UserInvitationStat, prom *model.InvitePromotion, conditionCurrencyMap map[string]model.InviteConditionCurrency, condition *model.InvitePromotionCondition, disbursedCount int64, targetsMap map[fulfilledTargetKey]*FulfilledTarget) *inviterRewardDecision {
	fulfilledTargets := make([]FulfilledTarget, 0, len(prom.Promotion.CurrencyCode))
	for _, currency := range prom.Promotion.CurrencyCode {
		target, ok := targetsMap[fulfilledTargetKey{userId: invite.InviteeId, currency: currency}]
		// 批量查询如果没有命中 (userId, currency) 视为未完成，跳过此币种
		if !ok {
			logx.WithContext(ctx).Infof("invitePromotion executeInviterPromotion missing fulfilled target invitee(%d) currency(%s)", invite.InviteeId, currency)
			continue
		}
		logx.WithContext(ctx).Infof("invitePromotion executeInviterPromotion invitee(%d) currency(%s) target(%+v)", invite.InviteeId, currency, target)
		if target.FulfilledTime == 0 {
			continue
		}
		fulfilledTargets = append(fulfilledTargets, *target)
	}

	// 按照目标完成时间排序
	sort.Slice(fulfilledTargets, func(i, j int) bool {
		return fulfilledTargets[i].FulfilledTime < fulfilledTargets[j].FulfilledTime
	})
	logx.WithContext(ctx).Infof("invitePromotion executeInviterPromotion invitee(%d) fulfilledTargets(%+v)", invite, fulfilledTargets)
	// 如果没有完成目标则跳过
	if len(fulfilledTargets) == 0 {
		return nil
	}
	// 不仅要满足条件，并且最小人数要对的上，最小人数如果不满足则这些人就算满足充值/下注了也不会给邀请人发奖励
	if disbursedCount+1 < int64(condition.MinInvitees) {
		return &inviterRewardDecision{markDisbursedOnly: true}
	}

	// 给最先完成的目标发放奖励
	return &inviterRewardDecision{
		reward: &inviteConditionParam{
			InviterId:              invite.InviterId,
			InviteeId:              invite.InviteeId,
			RecipientId:            invite.InviterId,
			TimeStart:              prom.Promotion.EventStart,
			TimeEnd:                prom.Promotion.EventEnd,
			DepositAmountThreshold: conditionCurrencyMap[fulfilledTargets[0].Currency].DepositAmountThreshold,
			RewardAmount:           conditionCurrencyMap[fulfilledTargets[0].Currency].RewardAmountPerInvitee,
			BetAmountThreshold:     conditionCurrencyMap[fulfilledTargets[0].Currency].BetAmountThreshold,
			CurrencyCode:           fulfilledTargets[0].Currency,
			PromotionId:            prom.PromotionId,
			ConditionId:            condition.Id,
			ConditionCurrencyId:    conditionCurrencyMap[fulfilledTargets[0].Currency].Id,
			InvitePromotion:        prom,
			CompanyId:              prom.Promotion.CompanyId,
			Source:                 promEnum.PromotionAwardSourceInviter,
		},
	}
}

type inviteConditionParam struct {
	InviterId              int64
	InviteeId              int64
	RecipientId            int64
	TimeStart              int64
	TimeEnd                int64
	DepositAmountThreshold decimal.Decimal
	BetAmountThreshold     decimal.Decimal
	RewardAmount           decimal.Decimal
	CurrencyCode           string
	PromotionId            int64
	ConditionId            int64
	ConditionCurrencyId    int64
	InvitePromotion        *model.InvitePromotion
	CompanyId              int64
	Source                 int
}

// batchValidateUserInviteCondition 通过一次 SumAmountForUserDepositList +
// 一次 SumValidBetAmount 拿到所有 (invitee, currency) 在各自时间窗口的充值/下注 sum，
// 然后按照与单查询版本一致的规则评估每条 param 是否达到发奖条件。
// 返回的 map 以 (InviteeId, CurrencyCode) 为 key，value 表示是否满足。
// 同 (InviteeId, CurrencyCode) 但时间窗口不同的 param 会被合并请求；evaluation 仍然按各自阈值进行。
func (t *invitePromotion) batchValidateUserInviteCondition(ctx context.Context, params []*inviteConditionParam) (map[fulfilledTargetKey]bool, error) {
	result := make(map[fulfilledTargetKey]bool, len(params))
	if len(params) == 0 {
		return result, nil
	}

	// 被邀请人只需要关注是否在活动期间满足条件，不需要知道什么时候满足条件；
	// TimeEnd 截到现在，避免向 RPC 请求未来时间段。
	now := time.Now().UnixMilli()
	for _, p := range params {
		if p.TimeEnd > now {
			p.TimeEnd = now
		}
	}

	// 按 (userId, timeStart, timeEnd) 合并 deposit 请求，相同窗口下的多个币种合并到同一个 UserDepositListRequest。
	type depositGroupKey struct {
		userId int64
		start  int64
		end    int64
	}
	depositGroups := make(map[depositGroupKey]map[string]struct{})
	// 按 (userId, currency, timeStart, timeEnd) 去重 bet 请求条目。
	type betGroupKey struct {
		userId   int64
		currency string
		start    int64
		end      int64
	}
	seenBet := make(map[betGroupKey]struct{}, len(params))
	betUsers := make([]*games.BetUserList, 0, len(params))

	for _, p := range params {
		dKey := depositGroupKey{userId: p.InviteeId, start: p.TimeStart, end: p.TimeEnd}
		if _, ok := depositGroups[dKey]; !ok {
			depositGroups[dKey] = make(map[string]struct{})
		}
		depositGroups[dKey][p.CurrencyCode] = struct{}{}

		bKey := betGroupKey{userId: p.InviteeId, currency: p.CurrencyCode, start: p.TimeStart, end: p.TimeEnd}
		if _, ok := seenBet[bKey]; ok {
			continue
		}
		seenBet[bKey] = struct{}{}
		betUsers = append(betUsers, &games.BetUserList{
			UserId:         p.InviteeId,
			Currency:       p.CurrencyCode,
			StartTimeStamp: p.TimeStart,
			EndTimeStamp:   p.TimeEnd,
		})
	}

	depositReqs := make([]*cashFlow.UserDepositListRequest, 0, len(depositGroups))
	for k, currs := range depositGroups {
		currencyList := make([]string, 0, len(currs))
		for c := range currs {
			currencyList = append(currencyList, c)
		}
		depositReqs = append(depositReqs, &cashFlow.UserDepositListRequest{
			UserId:          k.userId,
			Currency:        currencyList,
			CreateTimeStart: k.start,
			CreateTimeEnd:   k.end,
		})
	}

	cashFlowClient := cashFlow.NewCashFlowClient(t.svcCtx.CashFlowCli.Conn())
	gamesClient := games.NewGamesClient(t.svcCtx.GamesCli.Conn())

	var (
		depositResp *cashFlow.SumAmountForUserDepositListResponse
		betResp     *games.SumValidBetAmountResponse
	)
	err := mr.Finish(
		func() error {
			req := &cashFlow.SumAmountForUserDepositListRequest{UserDepositList: depositReqs}
			resp, err := cashFlowClient.SumAmountForUserDepositList(ctx, req)
			if err != nil || resp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("cashFlowClient.SumAmountForUserDepositList error! err(%+v) resp(%+v)", err, resp)
			}
			depositResp = resp
			return nil
		},
		func() error {
			req := &games.SumValidBetAmountRequest{UserList: betUsers}
			resp, err := gamesClient.SumValidBetAmount(ctx, req)
			if err != nil || resp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("gamesClient.SumValidBetAmount error! err(%+v) resp(%+v)", err, resp)
			}
			betResp = resp
			return nil
		},
	)
	if err != nil {
		return nil, err
	}

	depositLookup := make(map[fulfilledTargetKey]string)
	for userId, depositAmount := range depositResp.Sum {
		if depositAmount == nil {
			continue
		}
		for currency, amount := range depositAmount.Amount {
			depositLookup[fulfilledTargetKey{userId: userId, currency: currency}] = amount
		}
	}
	betLookup := make(map[fulfilledTargetKey]string, len(betResp.List))
	for _, info := range betResp.List {
		betLookup[fulfilledTargetKey{userId: info.UserId, currency: info.Currency}] = info.Amount
	}

	for _, p := range params {
		key := fulfilledTargetKey{userId: p.InviteeId, currency: p.CurrencyCode}
		totalDeposit := depositLookup[key]
		if totalDeposit == "" {
			totalDeposit = "0"
		}
		totalBet := betLookup[key]
		if totalBet == "" {
			totalBet = "0"
		}

		deposit, _ := decimal.NewFromString(totalDeposit)
		bet, _ := decimal.NewFromString(totalBet)
		logx.WithContext(ctx).Infof("invitePromotion batchValidateUserInvite param(%+v) totalDeposit(%s) totalBet(%s) decimalDeposit(%+v) decimalBet(%+v)", p, totalDeposit, totalBet, deposit, bet)

		// 边界条件的考虑和邀请人差不多，这里我们只要关注都为0的情况即可，主要是考虑有没有触发条件，
		// 假设至少有一个不为0，那么就肯定会有一笔充值或下注才能满足条件。
		if p.DepositAmountThreshold.IsZero() && p.BetAmountThreshold.IsZero() {
			result[key] = deposit.IsPositive() || bet.IsPositive()
			continue
		}

		if deposit.LessThan(p.DepositAmountThreshold) || bet.LessThan(p.BetAmountThreshold) {
			logx.WithContext(ctx).Infof("invitePromotion batchValidateUserInvite condition not met! param(%+v) totalDeposit(%s) totalBet(%s)", p, totalDeposit, totalBet)
			result[key] = false
			continue
		}
		result[key] = true
	}

	return result, nil
}

// inviteRewardItem 把一条待发奖 param 与其对应的待入库 transaction 绑在一起，
// 便于在批量插库后按 (InviteeId, CurrencyCode) 找到失败项并触发 kafka 发布。
type inviteRewardItem struct {
	Param *inviteConditionParam
	Txn   *model.PromotionTransaction
}

// buildInviteTransaction 把单条 param 物化成 promotion_transaction，
// unique_key 在内存里通过 idMaker 现场生成（依赖外层一次性拉到的 orderPrefix/timezone）。
func (t *invitePromotion) buildInviteTransaction(param *inviteConditionParam, orderPrefix, timezone string) *model.PromotionTransaction {
	snapshot := model.PromotionTransactionExtra{InvitePromotionSnapshot: param.InvitePromotion}
	// status=0(Pending) 在这里入库，让下游 disbursement workflow 跑完 GrantPromotion 才翻 1
	// 这样 Temporal workflow 终态失败时 compensate 路径能 soft-delete + 标 failed，scheduler 重跑可以重发
	return &model.PromotionTransaction{
		TransactionId:       t.getInvitePromotionTransactionId(param.InviteeId, param.InviterId, param.RecipientId, param.CurrencyCode),
		PromotionId:         param.PromotionId,
		ConditionId:         param.ConditionId,
		ConditionCurrencyId: param.ConditionCurrencyId,
		UserId:              param.RecipientId,
		Amount:              param.RewardAmount,
		Currency:            param.CurrencyCode,
		Extra:               datatypes.NewJSONType(snapshot),
		Key:                 int32(promotion.PromotionType_PromotionTypeInvite),
		Source:              param.Source,
		CompanyId:           param.CompanyId,
		NewUniqueKey:        idMaker.GenerateOrderIdNumberWithPrefix(orderPrefix, timezone),
		Status:              putils.Int8Ptr(promEnum.PromotionTransactionStatusPending),
	}
}

// batchApplyPromotionRewards 一次性把所有 reward 写入 promotion_transaction（ON CONFLICT DO NOTHING 保证幂等），
// 然后再按 item 顺序发布 kafka（PromotionTransactionSync + sendReward）。
// 返回 kafka 发布失败的 (InviteeId, CurrencyCode) 集合，由上层决定哪些 invite 需要 retry。
// 若批量 INSERT 整体失败，直接返回 err；上层应将所有相关 invitee 全部回收重试。
func (t *invitePromotion) batchApplyPromotionRewards(ctx context.Context, items []inviteRewardItem) (map[fulfilledTargetKey]struct{}, error) {
	failed := make(map[fulfilledTargetKey]struct{})
	if len(items) == 0 {
		return failed, nil
	}

	txns := make([]*model.PromotionTransaction, 0, len(items))
	for _, it := range items {
		txns = append(txns, it.Txn)
	}
	if err := t.svcCtx.Dao.PromotionTransactionDao().BatchCreateInviteTransaction(ctx, txns); err != nil {
		// duplicate 已由 OnConflict DoNothing 静默吞掉；这里都是真实写入失败
		return failed, fmt.Errorf("invitePromotion BatchCreateInviteTransaction error! err(%+v)", err)
	}

	// kafka 发布按 item 串行，逐条记录失败项；PromotionTransactionSync 内部已经 goroutine 异步，
	// 所以这里阻塞的只有 sendReward 的同步 publish。
	for _, it := range items {
		logic.PromotionTransactionSync(ctx, t.svcCtx, *it.Txn, t.kafkaBroker)
		if err := t.sendReward(ctx, it.Txn.TransactionId, it.Param.InviterId); err != nil {
			failed[fulfilledTargetKey{userId: it.Param.InviteeId, currency: it.Param.CurrencyCode}] = struct{}{}
		}
	}
	return failed, nil
}

func (t *invitePromotion) sendReward(ctx context.Context, transactionId string, inviterId int64) error {
	msg := mq.PromotionDisbursementSync{TransactionId: transactionId, UserId: inviterId}
	b, _ := json.Marshal(msg)
	err := t.kafkaBroker.Publish(subscriber.TopicInviteDisbursement, &broker.Message{Body: b, Header: map[string]string{kafkaPlugin.ShardKey: strconv.FormatInt(inviterId, 10)}})
	if err != nil {
		logx.WithContext(ctx).Errorf("publish subscriber.PromotionDisbursementSync msg(%+v) error err(%+v)", msg, err)
		return err
	}
	return nil
}

type FulfilledTarget struct {
	DepositAmount string // 完成的累积充值金额
	BetAmount     string // 完成的累积下注金额
	FulfilledTime int64  // 实际完成目标的时间
	Currency      string
}

type fulfilledTargetKey struct {
	userId   int64
	currency string
}

type fulfilledTargetQuery struct {
	UserId        int64
	Currency      string
	DepositTarget string
	BetTarget     string
}

// batchGetFulfilledTargetAmountTime 通过 BatchGetFirstFulfilledDepositTime / BatchGetFirstFulfilledBetTime
// 一次性获取所有 (userId, currency) 的首次满足充值/下注目标的时间，并按照与单查询版本一致的规则计算 FulfilledTime。
func (t *invitePromotion) batchGetFulfilledTargetAmountTime(ctx context.Context, start, end int64, queries []fulfilledTargetQuery) (map[fulfilledTargetKey]*FulfilledTarget, error) {
	result := make(map[fulfilledTargetKey]*FulfilledTarget, len(queries))
	if len(queries) == 0 {
		return result, nil
	}

	cashFlowClient := cashFlow.NewCashFlowClient(t.svcCtx.CashFlowCli.Conn())
	gamesClient := games.NewGamesClient(t.svcCtx.GamesCli.Conn())

	depositReqs := make([]*cashFlow.GetFirstFulfilledDepositTimeRequest, 0, len(queries))
	betItems := make([]*games.BatchGetFirstFulfilledBetTimeItem, 0, len(queries))
	for _, q := range queries {
		depositReqs = append(depositReqs, &cashFlow.GetFirstFulfilledDepositTimeRequest{
			UserId:          q.UserId,
			CurrencyCode:    q.Currency,
			TargetAmount:    q.DepositTarget,
			CreateTimeStart: start,
			CreateTimeEnd:   end,
		})
		betItems = append(betItems, &games.BatchGetFirstFulfilledBetTimeItem{
			UserId:         q.UserId,
			CurrencyCode:   q.Currency,
			TargetAmount:   q.BetTarget,
			StartTimeStamp: start,
			EndTimeStamp:   end,
		})
	}

	var (
		depositResp *cashFlow.BatchGetFirstFulfilledDepositTimeResponse
		betResp     *games.BatchGetFirstFulfilledBetTimeResponse
	)
	err := mr.Finish(
		func() error {
			req := &cashFlow.BatchGetFirstFulfilledDepositTimeRequest{Requests: depositReqs}
			resp, err := cashFlowClient.BatchGetFirstFulfilledDepositTime(ctx, req)
			if err != nil || resp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("cashFlowClient.BatchGetFirstFulfilledDepositTime error! err(%+v) resp(%+v)", err, resp)
			}
			depositResp = resp
			return nil
		},
		func() error {
			req := &games.BatchGetFirstFulfilledBetTimeRequest{Items: betItems}
			resp, err := gamesClient.BatchGetFirstFulfilledBetTime(ctx, req)
			if err != nil || resp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("gamesClient.BatchGetFirstFulfilledBetTime error! err(%+v) resp(%+v)", err, resp)
			}
			betResp = resp
			return nil
		},
	)
	if err != nil {
		return nil, err
	}

	type depositInfo struct {
		amount string
		time   int64
	}
	type betInfo struct {
		amount string
		time   int64
	}

	depositLookup := make(map[fulfilledTargetKey]depositInfo, len(depositResp.Items))
	for _, item := range depositResp.Items {
		depositLookup[fulfilledTargetKey{userId: item.UserId, currency: item.CurrencyCode}] = depositInfo{
			amount: item.AccumulatedAmount,
			time:   item.FirstFulfilledDepositTime,
		}
	}
	betLookup := make(map[fulfilledTargetKey]betInfo, len(betResp.Items))
	for _, item := range betResp.Items {
		betLookup[fulfilledTargetKey{userId: item.UserId, currency: item.CurrencyCode}] = betInfo{
			amount: item.AccumulatedBet,
			time:   item.FirstFulfilledBetTime,
		}
	}

	for _, q := range queries {
		key := fulfilledTargetKey{userId: q.UserId, currency: q.Currency}
		fulfilledTarget := &FulfilledTarget{Currency: q.Currency}
		var depositTime, betTime int64
		if di, ok := depositLookup[key]; ok {
			fulfilledTarget.DepositAmount = di.amount
			depositTime = di.time
		}
		if bi, ok := betLookup[key]; ok {
			fulfilledTarget.BetAmount = bi.amount
			betTime = bi.time
		}

		depositTargetNum, err := decimal.NewFromString(q.DepositTarget)
		if err != nil {
			return nil, fmt.Errorf("batchGetFulfilledTargetAmountTime.depositTarget value error! err(%+v) value(%+v)", err, q.DepositTarget)
		}
		betTargetNum, err := decimal.NewFromString(q.BetTarget)
		if err != nil {
			return nil, fmt.Errorf("batchGetFulfilledTargetAmountTime.betTarget value error! err(%+v) value(%+v)", err, q.BetTarget)
		}

		logx.WithContext(ctx).Infof("invitePromotion batchGetFulfilledTargetAmountTime userId(%d) currency(%s) depositTime(%d) betTime(%d) targetDeposit(%s) targetBet(%s)", q.UserId, q.Currency, depositTime, betTime, q.DepositTarget, q.BetTarget)

		if !depositTargetNum.IsZero() && !betTargetNum.IsZero() {
			//如果两个target都为非0，那必须都满足条件，既完成时间都为非0
			if depositTime != 0 && betTime != 0 {
				fulfilledTarget.FulfilledTime = max(betTime, depositTime)
			}
		} else if depositTargetNum.IsZero() || betTargetNum.IsZero() {
			//如果两个target都为0，则必须充值或下注过才能发奖励，上面两个查询必定有一个是满足条件的会返回非0的时间，我们取两者之间最大的即可
			//如果只有一个target为0，我们只需要关注另一个target的完成时间是否为非0，如果大于0就是可以发放奖励的触发条件，我们也取两者之间的最大的即可
			if depositTime != 0 || betTime != 0 {
				fulfilledTarget.FulfilledTime = max(betTime, depositTime)
			}
		}
		result[key] = fulfilledTarget
	}

	return result, nil
}

func (t *invitePromotion) lookupPromotionCondition(ctx context.Context, prom *model.InvitePromotion, disbursedCount int64) *model.InvitePromotionCondition {
	sort.Slice(prom.InvitationPromotionConditionList, func(i, j int) bool {
		return prom.InvitationPromotionConditionList[i].MinInvitees < prom.InvitationPromotionConditionList[j].MinInvitees
	})

	for _, condition := range prom.InvitationPromotionConditionList {
		if int32(disbursedCount) < condition.MaxInvitees {
			return &condition
		}
	}
	logx.WithContext(ctx).Infof("invitePromotion lookupCurrentCondition no condition found! disbursedCount(%d) prom(%+v)", disbursedCount, prom)
	return nil
}

func (t *invitePromotion) getInvitePromotionTransactionId(inviteeId, inviterId, recipientId int64, currency string) string {
	return fmt.Sprintf("[%d-%d]-%d-%s", inviteeId, inviterId, recipientId, currency)
}

// getInvitePromotionOrderInfo 每轮调度只拉一次 companyBasicInfo（orderPrefix + timezone），
// 之后 buildInviteTransaction 在内存里给每条 txn 现场算 newUniqueKey，避免对每条奖励都打 system RPC。
func (t *invitePromotion) getInvitePromotionOrderInfo(ctx context.Context, companyId int64) (orderPrefix, timezone string, err error) {
	timezone = "UTC"
	companyBasicInfo, rpcErr := system.NewSystemClient(t.svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(ctx, &system.GetCompanyBasicInfoRequest{CompanyId: companyId})
	if rpcErr != nil {
		return "", timezone, fmt.Errorf("system.NewSystemClient.GetCompanyBasicInfo error! err(%+v)", rpcErr)
	}
	if companyBasicInfo.BaseResp.Code != svcErr.Success {
		return "", timezone, fmt.Errorf("system.NewSystemClient.GetCompanyBasicInfo error! resp(%+v)", companyBasicInfo)
	}
	if companyBasicInfo != nil {
		timezone = companyBasicInfo.CompanyBasicInfo.Timezone
		orderPrefix = companyBasicInfo.CompanyBasicInfo.OrderPrefix
	}
	return orderPrefix, timezone, nil
}
