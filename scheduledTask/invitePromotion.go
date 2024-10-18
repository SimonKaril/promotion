package scheduledTask

import (
	"context"
	"encoding/json"
	"fmt"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/subscriber"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"gorm.io/datatypes"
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
		registerDayMidnight := registerDay.Truncate(24 * time.Hour)
		duration := time.Hour * 24 * time.Duration(prom.InvitePromotionCustom.DateRangeLimit)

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
				ConditionId:            0,
				ConditionCurrencyId:    conditionCurrencyMap[currency].Id,
				InvitePromotion:        prom,
			}
			if rewardErr := t.applyPromotionRewards(ctx, param); rewardErr != nil {
				err = rewardErr
			}
		}
		// 任意一条reward失败，都不更新invitee的disbursed状态以便之后重试
		if err != nil {
			continue
		}
		toSave := &model.UserInvitationStat{
			Id:               invite.Id,
			InviteeDisbursed: true,
		}
		err = t.svcCtx.Dao.UserInvitationStatsDao().Update(ctx, toSave)
		if err != nil {
			logx.Errorf("invitePromotion update invitee UserInviteStat error! err(%+v)", err)
		}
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
		condition := t.lookupPromotionCondition(prom, disbursedCount)
		if condition == nil {
			continue
		}
		conditionCurrencyMap := make(map[string]model.InviteConditionCurrency)
		for _, info := range condition.CurrencyAmountInfoList {
			conditionCurrencyMap[info.Currency] = info
		}
		for _, invite := range invites {
			for _, currency := range prom.Promotion.CurrencyCode {
				param := &inviteConditionParam{
					InviterId:              invite.InviterId,
					InviteeId:              invite.InviteeId,
					RecipientId:            invite.InviterId,
					TimeStart:              prom.Promotion.EventStart,
					TimeEnd:                prom.Promotion.EventEnd,
					DepositAmountThreshold: conditionCurrencyMap[currency].DepositAmountThreshold,
					RewardAmount:           conditionCurrencyMap[currency].RewardAmountPerInvitee,
					BetAmountThreshold:     conditionCurrencyMap[currency].BetAmountThreshold,
					CurrencyCode:           currency,
					PromotionId:            prom.PromotionId,
					ConditionId:            condition.Id,
					ConditionCurrencyId:    conditionCurrencyMap[currency].Id,
					InvitePromotion:        prom,
				}
				if rewardErr := t.applyPromotionRewards(ctx, param); rewardErr != nil {
					err = rewardErr
				}
			}
			if err != nil {
				continue
			}
			toSave := &model.UserInvitationStat{
				Id:        invite.Id,
				Disbursed: true,
			}
			err = t.svcCtx.Dao.UserInvitationStatsDao().Update(ctx, toSave)
			if err != nil {
				logx.Errorf("invitePromotion update inviter UserInviteStat error! err(%+v)", err)
			}
			disbursedCounts[inviter]++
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
	ConditionCurrencyId    int64
	InvitePromotion        *model.InvitePromotion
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

func (t *invitePromotion) applyPromotionRewards(ctx context.Context, param *inviteConditionParam) error {
	if ok := t.validateUserInvite(ctx, param); !ok {
		logx.Errorf("invitePromotion applyPromotionRewards validateUserInvite failed param(%+v)", param)
		return errors.New("invitePromotion applyPromotionRewards validateUserInvite failed")
	}

	snapshot := model.PromotionTransactionExtra{InvitePromotionSnapshot: param.InvitePromotion}
	txn := &model.PromotionTransaction{
		TransactionId:       t.getInvitePromotionTransactionId(param.InviteeId, param.InviterId, param.RecipientId, param.CurrencyCode),
		PromotionId:         param.PromotionId,
		ConditionId:         param.ConditionId,
		ConditionCurrencyId: param.ConditionCurrencyId,
		UserId:              param.RecipientId,
		Amount:              param.RewardAmount,
		Currency:            param.CurrencyCode,
		Extra:               datatypes.NewJSONType(snapshot),
	}

	if err := t.svcCtx.Dao.PromotionTransactionDao().CreateInviteTransaction(ctx, txn); err != nil {
		if !utils.IsDuplicateKeyError(err) {
			logx.Errorf("invitePromotion applyPromotionRewards CreateInviteTransaction error! err(%+v)", err)
			return err
		}
	}
	return t.sendReward(txn.TransactionId, param.InviterId)
}

func (t *invitePromotion) sendReward(transactionId string, inviterId int64) error {
	msg := subscriber.PromotionDisbursementSync{TransactionId: transactionId, UserId: inviterId}
	b, _ := json.Marshal(msg)
	err := t.kafkaBroker.Publish(subscriber.TopicInviteDisbursement, &broker.Message{Body: b})
	if err != nil {
		logx.Errorf("publish subscriber.PromotionDisbursementSync msg(%+v) error err(%+v)", msg, err)
		return err
	}
	return nil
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

func (t *invitePromotion) lookupPromotionCondition(prom *model.InvitePromotion, disbursedCount int64) *model.InvitePromotionCondition {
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

func (t *invitePromotion) getInvitePromotionTransactionId(inviteeId, inviterId, recipientId int64, currency string) string {
	return fmt.Sprintf("[%d-%d]-%d-%s", inviteeId, inviterId, recipientId, currency)
}
