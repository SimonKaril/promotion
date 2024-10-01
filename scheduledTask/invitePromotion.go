package scheduledTask

import (
	"context"
	"encoding/json"
	"fmt"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"sort"
	"time"
)

type invitePromotion struct {
	svcCtx      *svc.ServiceContext
	kafkaBroker broker.Broker
}

func (t *invitePromotion) run() {
	ctx := context.Background()
	proms := t.fetchInvitePromotions(ctx)
	for _, p := range proms {
		t.executePromotion(ctx, &p)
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
		logx.Errorf("invitePromotion getInvitePromotions error! err(%+v)", err)
		return nil
	}

	return proms
}

type inviterInvites map[int64][]model.UserInvitationStat

func (t *invitePromotion) executePromotion(ctx context.Context, prom *model.InvitePromotion) {
	t.executeInviterPromotion(ctx, prom)
	t.executeInviteePromotion(ctx, prom)
}

func (t *invitePromotion) executeInviteePromotion(ctx context.Context, prom *model.InvitePromotion) {
	if !prom.InvitePromotionCustom.IsInviteePromotionOn {
		return
	}
	inviteList, _, err := t.svcCtx.Dao.UserInvitationStatsDao().List(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatInviteeDisbursedScope(false))
	if err != nil {
		logx.Errorf("invitePromotion executeInviteePromotion processPromotion error! err(%+v)", err)
		return
	}

	logx.Debugf("invitePromotion executeInviteePromotion %d invitees with promotionId(%d)", len(inviteList), prom.PromotionId)

	for _, invite := range inviteList {
		duration := time.Hour * 24 * time.Duration(prom.InvitePromotionCustom.DateRangeLimit)
		end := time.UnixMilli(invite.InviteeRegisterTime).Add(duration)
		param := &inviteConditionParam{
			InviterId:              invite.InviterId,
			InviteeId:              invite.InviteeId,
			RecipientId:            invite.InviteeId,
			TimeStart:              invite.InviteeRegisterTime,
			TimeEnd:                end.UnixMilli(),
			DepositAmountThreshold: prom.InvitePromotionCustom.DepositAmountThreshold,
			BetAmountThreshold:     prom.InvitePromotionCustom.BetAmountThreshold,
			RewardAmount:           prom.InvitePromotionCustom.RewardAmount,
			CurrencyCode:           prom.Promotion.CurrencyCode,
			PromotionId:            prom.PromotionId,
			ConditionId:            0,
		}
		if ok := t.validateUserInvite(ctx, param); !ok {
			continue
		}
		toSave := &model.UserInvitationStat{
			Id:               invite.Id,
			InviteeDisbursed: true,
		}
		t.applyPromotionRewards(ctx, param, toSave)
	}
}

func (t *invitePromotion) executeInviterPromotion(ctx context.Context, prom *model.InvitePromotion) {
	inviteList, _, err := t.svcCtx.Dao.UserInvitationStatsDao().List(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatDisbursedScope(false))
	if err != nil {
		logx.Errorf("invitePromotion executeInviterPromotion List error! err(%+v)", err)
		return
	}

	// 根据邀请人分组
	invitesByInviter := make(inviterInvites)
	for _, invite := range inviteList {
		invitesByInviter[invite.InviterId] = append(invitesByInviter[invite.InviterId], invite)
	}

	// 获取邀请人已经收到邀请奖励的人数
	disbursedCounts, err := t.svcCtx.Dao.UserInvitationStatsDao().CountGroupByInviter(ctx,
		db.InviteStatCompanyScope(prom.Promotion.CompanyId),
		db.InviteStatRegisterTimeRangeScope(prom.Promotion.EventStart, prom.Promotion.EventEnd),
		db.InviteStatDisbursedScope(true))
	if err != nil {
		logx.Errorf("invitePromotion executeInviterPromotion CountGroupByInviter error! err(%+v)", err)
		return
	}
	logx.Infof("invitePromotion executePromotion %d inviters with %d inviters received invite promotionId(%d)", len(invitesByInviter), len(disbursedCounts), prom.PromotionId)

	for inviter, invites := range invitesByInviter {
		disbursedCount := disbursedCounts[inviter]
		condition := t.lookupCurrentCondition(prom, disbursedCount)
		if condition == nil {
			continue
		}
		for _, invite := range invites {
			param := &inviteConditionParam{
				InviterId:              invite.InviterId,
				InviteeId:              invite.InviteeId,
				RecipientId:            invite.InviterId,
				TimeStart:              prom.Promotion.EventStart,
				TimeEnd:                prom.Promotion.EventEnd,
				DepositAmountThreshold: condition.DepositAmountThreshold,
				RewardAmount:           condition.RewardAmountPerInvitee,
				BetAmountThreshold:     condition.BetAmountThreshold,
				CurrencyCode:           prom.Promotion.CurrencyCode,
				PromotionId:            prom.PromotionId,
				ConditionId:            condition.Id,
			}
			toSave := &model.UserInvitationStat{
				Id:        invite.Id,
				Disbursed: true,
			}
			t.applyPromotionRewards(ctx, param, toSave)
		}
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
}

func (t *invitePromotion) validateUserInvite(ctx context.Context, param *inviteConditionParam) bool {
	if param.TimeEnd > time.Now().UnixMilli() {
		param.TimeEnd = time.Now().UnixMilli()
	}
	totalDeposit, totalBet, err := t.getTotalDepositAndTotalBet(ctx, param.InviteeId, param.TimeStart, param.TimeEnd, param.CurrencyCode)
	if err != nil {
		logx.Errorf("invitePromotion validateUserInvite getTotalDepositAndTotalBet error! err(%+v)", err)
		return false
	}
	logx.Debugf("invitePromotion validateUserInvite param(%+v) totalDeposit(%s) totalBet(%s)", param, totalDeposit, totalBet)

	deposit, _ := decimal.NewFromString(totalDeposit)
	bet, _ := decimal.NewFromString(totalBet)

	if deposit.GreaterThanOrEqual(param.DepositAmountThreshold) && bet.GreaterThanOrEqual(param.BetAmountThreshold) {
		return true
	}

	return false
}

func (t *invitePromotion) applyPromotionRewards(ctx context.Context, param *inviteConditionParam, invite *model.UserInvitationStat) {
	if ok := t.validateUserInvite(ctx, param); !ok {
		return
	}

	txn := &model.PromotionTransaction{
		TransactionId: t.getInvitePromotionTransactionId(param.InviteeId, param.InviterId, param.RecipientId),
		PromotionId:   param.PromotionId,
		ConditionId:   param.ConditionId,
		UserId:        param.RecipientId,
		Amount:        param.RewardAmount,
	}

	if err := t.svcCtx.Dao.PromotionTransactionDao().CreateInviteTransaction(ctx, txn, invite); err != nil {
		logx.Errorf("invitePromotion applyPromotionRewards CreateInviteTransaction error! err(%+v)", err)
		return
	}
	t.sendReward(txn.TransactionId, param.InviterId)
}

func (t *invitePromotion) sendReward(transactionId string, inviterId int64) {
	msg := subscriber.PromotionDisbursementSync{TransactionId: transactionId, UserId: inviterId}
	b, _ := json.Marshal(msg)
	err := t.kafkaBroker.Publish(subscriber.TopicInviteDisbursement, &broker.Message{Body: b})
	if err != nil {
		logx.Errorf("publish subscriber.PromotionDisbursementSync msg(%+v) error err(%+v)", msg, err)
	}
}

func (t *invitePromotion) getTotalDepositAndTotalBet(ctx context.Context, userId, start, end int64, currencyCode string) (deposit, bet string, err error) {
	cashFlowClient := cashFlow.NewCashFlowClient(t.svcCtx.CashFlowCli.Conn())
	financeClient := finance.NewFinanceClient(t.svcCtx.FinanceCli.Conn())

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
			req := &finance.SumGameBetForUserRequest{
				UserId:       userId,
				CurrencyCode: currencyCode,
			}
			if start > 0 {
				req.CreateTimeStart = start
				req.CreateTimeEnd = end
			}
			betResp, err := financeClient.SumGameBetForUser(ctx, req)
			if err != nil || betResp.BaseResp.Code != svcErr.Success {
				return fmt.Errorf("financeClient.SumGameBetForUser error! err(%+v) resp(%+v)", err, betResp)
			}
			bet = betResp.Sum
			return nil
		})
	return
}

func (t *invitePromotion) lookupCurrentCondition(prom *model.InvitePromotion, disbursedCount int64) *model.InvitePromotionCondition {
	sort.Slice(prom.InvitationPromotionConditionList, func(i, j int) bool {
		return prom.InvitationPromotionConditionList[i].MinInvitees < prom.InvitationPromotionConditionList[j].MinInvitees
	})

	for _, condition := range prom.InvitationPromotionConditionList {
		if int32(disbursedCount) < condition.MaxInvitees {
			return &condition
		}
	}
	logx.Infof("invitePromotion lookupCurrentCondition no condition found! disbursedCount(%d) prom(%+v)", disbursedCount, prom)
	return nil
}

func (t *invitePromotion) getInvitePromotionTransactionId(inviteeId, inviterId, recipientId int64) string {
	return fmt.Sprintf("[%d-%d]-%d", inviteeId, inviterId, recipientId)
}
