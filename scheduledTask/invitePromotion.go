package scheduledTask

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"git.168tzi.com/cash/common/idMaker"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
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

func (t *invitePromotion) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	// 触发标记式处理：只评估这一轮被充值 / 流水 topic 标记过的 invitee。
	// PopAllUserIds 原子读取并清空 redis set；本轮之后再被标记的 userId 会进入下一轮。
	pendingUserIds, err := t.svcCtx.Cache.InviteCache().PopAllUserIds(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion PopAllUserIds err(%+v)", err)
		return
	}
	if len(pendingUserIds) == 0 {
		logx.WithContext(ctx).Infof("invitePromotion no pending userIds, skip this round")
		return
	}
	logx.WithContext(ctx).Infof("invitePromotion processing %d pending invitee userIds", len(pendingUserIds))

	// 本轮处理失败的 userId 会被回收到 retryUserIds，run 结束时整体重新入队，
	// 等待下一轮 cron 重试；DB 上的 disbursed 标记防止重复发奖。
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

	conditionCurrencyMap := make(map[string]model.InvitePromotionCustomCurrency)
	for _, info := range prom.InvitePromotionCustom.CurrencyAmountInfoList {
		conditionCurrencyMap[info.Currency] = info
	}

	companyResp, err := users.NewUsersClient(t.svcCtx.UsersCli.Conn()).GetCompanyDetails(ctx, &users.GetCompanyDetailsRequest{Id: prom.Promotion.CompanyId})
	if err != nil || companyResp.BaseResp.Code != svcErr.Success {
		return
	}

	timezone := companyResp.Element.Company.CompanyExtra.Timezone
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}

	for _, invite := range inviteList {
		registerDay := time.UnixMilli(invite.InviteeRegisterTime).In(loc)
		registerDayMidnight := utils.TruncateToDayByTimezone(registerDay)
		duration := time.Hour * 24 * time.Duration(prom.InvitePromotionCustom.DateRangeLimit)
		var hasError bool
		end := registerDayMidnight.Add(duration)
		for _, currency := range prom.Promotion.CurrencyCode {
			param := &inviteConditionParam{
				InviterId:              invite.InviterId,
				InviteeId:              invite.InviteeId,
				RecipientId:            invite.InviteeId,
				TimeStart:              invite.InviteeRegisterTime,
				TimeEnd:                end.UnixMilli(),
				DepositAmountThreshold: conditionCurrencyMap[currency].DepositAmountThreshold,
				BetAmountThreshold:     conditionCurrencyMap[currency].BetAmountThreshold,
				RewardAmount:           conditionCurrencyMap[currency].RewardAmount,
				CurrencyCode:           currency,
				PromotionId:            prom.PromotionId,
				ConditionId:            conditionCurrencyMap[currency].Id,
				ConditionCurrencyId:    conditionCurrencyMap[currency].Id,
				InvitePromotion:        prom,
				CompanyId:              prom.Promotion.CompanyId,
				Source:                 promEnum.PromotionAwardSourceInvitee,
			}
			meet, err := t.validateUserInviteCondition(ctx, param)
			if err != nil {
				logx.WithContext(ctx).Errorf("invitePromotion validateUserInviteCondition error! err(%+v)", err)
				hasError = true
				continue
			}
			if !meet {
				continue
			}
			if err = t.applyPromotionRewards(ctx, param); err != nil {
				hasError = true
			}
		}
		// 任意一条reward失败，都不更新invitee的disbursed状态以便之后重试，
		// 同时把该 userId 标记为需要重新入队，下一轮 cron 再处理一次。
		if hasError {
			retryUserIds[invite.InviteeId] = struct{}{}
			continue
		}
		toSave := &model.UserInvitationStat{
			Id:               invite.Id,
			InviteeDisbursed: true,
		}
		err = t.svcCtx.Dao.UserInvitationStatsDao().Update(ctx, toSave)
		if err != nil {
			logx.WithContext(ctx).Errorf("invitePromotion update invitee UserInviteStat error! err(%+v)", err)
			retryUserIds[invite.InviteeId] = struct{}{}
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
			t.handleInvite(ctx, &invite, prom, conditionCurrencyMap, condition, disbursedCount, retryUserIds)
			disbursedCounts[inviter]++
		}
	}
}

func (t *invitePromotion) handleInvite(ctx context.Context, invite *model.UserInvitationStat, prom *model.InvitePromotion, conditionCurrencyMap map[string]model.InviteConditionCurrency, condition *model.InvitePromotionCondition, disbursedCount int64, retryUserIds map[int64]struct{}) {
	fulfilledTargets := make([]FulfilledTarget, 0, len(prom.Promotion.CurrencyCode))
	for _, currency := range prom.Promotion.CurrencyCode {
		target, err := t.getFulfilledTargetAmountTime(ctx, invite.InviteeId, prom.Promotion.EventStart, prom.Promotion.EventEnd, currency, conditionCurrencyMap[currency].DepositAmountThreshold.String(), conditionCurrencyMap[currency].BetAmountThreshold.String())
		// 获取目标完成时间出现错误则直接停止，所有货币的目标完成时间需要同时获得。
		// 如果目标没有完成， FulfillTime 为 0
		if err != nil {
			logx.WithContext(ctx).Errorf("invitePromotion executeInviterPromotion getFulfilledTargetAmountTime error! err(%+v)", err)
			retryUserIds[invite.InviteeId] = struct{}{}
			return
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
		return
	}
	// 不仅要满足条件，并且最小人数要对的上，最小人数如果不满足则这些人就算满足充值/下注了也不会给邀请人发奖励
	if disbursedCount+1 < int64(condition.MinInvitees) {
		toSave := &model.UserInvitationStat{
			Id:        invite.Id,
			Disbursed: true,
		}
		err := t.svcCtx.Dao.UserInvitationStatsDao().Update(ctx, toSave)
		if err != nil {
			logx.WithContext(ctx).Errorf("invitePromotion update inviter UserInviteStat error! err(%+v)", err)
		}
		return
	}

	// 给最先完成的目标发放奖励
	param := &inviteConditionParam{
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
	}
	err := t.applyPromotionRewards(ctx, param)
	if err != nil {
		retryUserIds[invite.InviteeId] = struct{}{}
		return
	}
	toSave := &model.UserInvitationStat{
		Id:        invite.Id,
		Disbursed: true,
	}
	err = t.svcCtx.Dao.UserInvitationStatsDao().Update(ctx, toSave)
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion update inviter UserInviteStat error! err(%+v)", err)
		retryUserIds[invite.InviteeId] = struct{}{}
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

func (t *invitePromotion) validateUserInviteCondition(ctx context.Context, param *inviteConditionParam) (bool, error) {
	// 被邀请人只需要关注是否在活动期间满足条件，不需要知道上面时候满足条件
	if param.TimeEnd > time.Now().UnixMilli() {
		param.TimeEnd = time.Now().UnixMilli()
	}
	totalDeposit, totalBet, err := t.getTotalDepositAndTotalBet(ctx, param.InviteeId, param.TimeStart, param.TimeEnd, param.CurrencyCode)
	if err != nil {
		return false, fmt.Errorf("invitePromotion validateUserInvite getTotalDepositAndTotalBet error! err(%+v)", err)
	}

	deposit, _ := decimal.NewFromString(totalDeposit)
	bet, _ := decimal.NewFromString(totalBet)
	logx.WithContext(ctx).Infof("invitePromotion validateUserInvite param(%+v) totalDeposit(%s) totalBet(%s) decimalDeposit(%+v) decimalBet(%+v)", param, totalDeposit, totalBet, deposit, bet)

	//边界条件的考虑和邀请人差不多，这里我们只要关注都为0的情况即可，主要是考虑有没有触发条件，假设至少有一个不为0，那么就肯定会有一笔充值或下注才能满足条件
	if param.DepositAmountThreshold.IsZero() && param.BetAmountThreshold.IsZero() {
		if deposit.IsPositive() || bet.IsPositive() { //作为触发条件的判断
			return true, nil
		} else { //0, 0的情况下面的LessThan条件判断不能正确返回error
			return false, nil
		}
	}

	if deposit.LessThan(param.DepositAmountThreshold) || bet.LessThan(param.BetAmountThreshold) {
		logx.WithContext(ctx).Infof("invitePromotion validateUserInvite condition not met! param(%+v) totalDeposit(%s) totalBet(%s)", param, totalDeposit, totalBet)
		return false, nil
	}

	return true, nil
}

func (t *invitePromotion) applyPromotionRewards(ctx context.Context, param *inviteConditionParam) error {
	snapshot := model.PromotionTransactionExtra{InvitePromotionSnapshot: param.InvitePromotion}
	newUniqueKey, err := t.getInvitePromotionTransactionNewUniqueKey(ctx, param.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("invitePromotion applyPromotionRewards getInvitePromotionTransactionNewUniqueKey error! err(%+v)", err)
		return err
	}
	// status=0(Pending) 在这里入库，让下游 disbursement workflow 跑完 GrantPromotion 才翻 1
	// 这样 Temporal workflow 终态失败时 compensate 路径能 soft-delete + 标 failed，scheduler 重跑可以重发
	txn := &model.PromotionTransaction{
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
		NewUniqueKey:        newUniqueKey,
		Status:              putils.Int8Ptr(promEnum.PromotionTransactionStatusPending),
	}

	if err := t.svcCtx.Dao.PromotionTransactionDao().CreateInviteTransaction(ctx, txn); err != nil {
		if !utils.IsDuplicateKeyError(err) {
			logx.WithContext(ctx).Errorf("invitePromotion applyPromotionRewards CreateInviteTransaction error! err(%+v)", err)
			return err
		}
	}

	logic.PromotionTransactionSync(ctx, t.svcCtx, *txn, t.kafkaBroker)
	return t.sendReward(ctx, txn.TransactionId, param.InviterId)
}

func (t *invitePromotion) sendReward(ctx context.Context, transactionId string, inviterId int64) error {
	msg := mq.PromotionDisbursementSync{TransactionId: transactionId, UserId: inviterId}
	b, _ := json.Marshal(msg)
	err := t.kafkaBroker.Publish(subscriber.TopicInviteDisbursement, &broker.Message{Body: b})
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

func (t *invitePromotion) getFulfilledTargetAmountTime(ctx context.Context, userId, start, end int64, currencyCode, depositTarget, betTarget string) (*FulfilledTarget, error) {
	cashFlowClient := cashFlow.NewCashFlowClient(t.svcCtx.CashFlowCli.Conn())
	//financeClient := finance.NewFinanceClient(t.svcCtx.FinanceCli.Conn())
	gamesClient := games.NewGamesClient(t.svcCtx.GamesCli.Conn())

	var (
		fulfilledTarget FulfilledTarget
		depositTime     int64
		betTime         int64
	)
	err := mr.Finish(
		func() error {
			req := &cashFlow.GetFirstFulfilledDepositTimeRequest{
				UserId:          userId,
				CurrencyCode:    currencyCode,
				TargetAmount:    depositTarget,
				CreateTimeStart: start,
				CreateTimeEnd:   end,
			}
			depositResp, err := cashFlowClient.GetFirstFulfilledDepositTime(ctx, req)
			if err != nil || depositResp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("cashFlowClient.GetFirstFulfilledDepositTime error! err(%+v) resp(%+v)", err, depositResp)
			}
			fulfilledTarget.DepositAmount = depositResp.AccumulatedAmount
			depositTime = depositResp.FirstFulfilledDepositTime
			return nil
		}, func() error {
			req := &games.GetFirstFulfilledBetTimeRequest{
				UserId:         userId,
				Currency:       currencyCode,
				TargetAmount:   betTarget,
				StartTimeStamp: start,
				EndTimeStamp:   end,
			}
			betResp, err := gamesClient.GetFirstFulfilledBetTime(ctx, req)
			if err != nil || betResp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("gamesClient.GetFirstFulfilledBetTime error! err(%+v) resp(%+v)", err, betResp)
			}
			fulfilledTarget.BetAmount = betResp.AccumulatedBet
			betTime = betResp.FirstFulfilledBetTime
			return nil
		})
	if err != nil {
		return nil, err
	}

	depositTargetNum, err := decimal.NewFromString(depositTarget)
	if err != nil {
		return nil, fmt.Errorf("getFulfilledTargetAmountTime.depositTarget value error! err(%+v) value(%+v)", err, depositTarget)
	}
	betTargetNum, err := decimal.NewFromString(betTarget)
	if err != nil {
		return nil, fmt.Errorf("getFulfilledTargetAmountTime.depositTarget value error! err(%+v) value(%+v)", err, depositTarget)
	}

	logx.Infof("invitePromotion getFulfilledTargetAmountTime userId(%d) currency(%s) depositTime(%d) betTime(%d) targetDeposit(%s) targetBet(%s)", userId, currencyCode, depositTime, betTime, depositTarget, betTarget)
	fulfilledTarget.Currency = currencyCode
	if !depositTargetNum.IsZero() && !betTargetNum.IsZero() {
		//如果两个target都为非0，那必须都满足条件，既完成时间都为非0
		if depositTime != 0 && betTime != 0 {
			fulfilledTarget.FulfilledTime = max(betTime, depositTime)
		}
		return &fulfilledTarget, nil
	} else if depositTargetNum.IsZero() || betTargetNum.IsZero() {
		//如果两个target都为0，则必须充值或下注过才能发奖励，上面两个查询必定有一个是满足条件的会返回非0的时间，我们取两者之间最大的即可
		//如果只有一个target为0，我们只需要关注另一个target的完成时间是否为非0，如果大于0就是可以发放奖励的触发条件，我们也取两者之间的最大的即可
		if depositTime != 0 || betTime != 0 {
			fulfilledTarget.FulfilledTime = max(betTime, depositTime)
		}
		return &fulfilledTarget, nil
	}

	return &fulfilledTarget, nil
}

func (t *invitePromotion) getTotalDepositAndTotalBet(ctx context.Context, userId, start, end int64, currencyCode string) (deposit, bet string, err error) {
	cashFlowClient := cashFlow.NewCashFlowClient(t.svcCtx.CashFlowCli.Conn())
	//financeClient := finance.NewFinanceClient(t.svcCtx.FinanceCli.Conn())
	gamesClient := games.NewGamesClient(t.svcCtx.GamesCli.Conn())

	if start > 0 && end > 0 {
		now := time.Now().UnixMilli()
		if now < end {
			end = now
		}
	}

	err = mr.Finish(
		func() error {
			req := &cashFlow.SumAmountForUserDepositRequest{
				UserId:   userId,
				Currency: currencyCode,
			}
			if start > 0 {
				req.CreateTimeStart = start
				req.CreateTimeEnd = end
			}
			depositResp, err := cashFlowClient.SumAmountForUserDeposit(ctx, req)
			if err != nil || depositResp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("cashFlowClient.SumAmountForUserDeposit error! err(%+v) resp(%+v)", err, depositResp)
			}
			deposit = depositResp.Sum
			return nil
		}, func() error {
			userReq := &games.BetUserList{UserId: userId, Currency: currencyCode}
			if start > 0 {
				userReq.StartTimeStamp = start
				userReq.EndTimeStamp = end
			}
			req := &games.SumValidBetAmountRequest{
				UserList: []*games.BetUserList{userReq},
			}

			betResp, err := gamesClient.SumValidBetAmount(ctx, req)
			if err != nil || betResp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("gamesClient.SumGameBetForUser error! err(%+v) resp(%+v)", err, betResp)
			}
			sum := ""
			if len(betResp.List) == 0 || betResp.List[0].Amount == "" {
				sum = "0"
			} else {
				sum = betResp.List[0].Amount
			}
			bet = sum
			return nil
		})
	return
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

func (t *invitePromotion) getInvitePromotionTransactionNewUniqueKey(ctx context.Context, companyId int64) (string, error) {
	companyBasicInfo, err := system.NewSystemClient(t.svcCtx.SystemCli.Conn()).GetCompanyBasicInfo(ctx, &system.GetCompanyBasicInfoRequest{CompanyId: companyId})
	if err != nil {
		return "", fmt.Errorf("system.NewSystemClient.GetCompanyBasicInfo error! err(%+v)", err)
	}
	if companyBasicInfo.BaseResp.Code != svcErr.Success {
		return "", fmt.Errorf("system.NewSystemClient.GetCompanyBasicInfo error! resp(%+v)", companyBasicInfo)
	}
	timezone := "UTC"
	orderPrefix := ""
	if companyBasicInfo != nil {
		timezone = companyBasicInfo.CompanyBasicInfo.Timezone
		orderPrefix = companyBasicInfo.CompanyBasicInfo.OrderPrefix
	}
	newUniqueKey := idMaker.GenerateOrderIdNumberWithPrefix(orderPrefix, timezone)
	return newUniqueKey, nil
}
