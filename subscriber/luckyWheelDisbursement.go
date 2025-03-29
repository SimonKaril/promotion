package subscriber

import (
	"context"
	"encoding/json"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"time"
)

func (p *MQSubHandler) processLuckyWheelPromotion(ctx context.Context, currency string, userId, createTime int64) error {
	userResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", err)
		return err
	}
	if userResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", userResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", userResp.BaseResp)
	}

	if userResp.User.UserType != int32(users.UserType_UserTypeMember) {
		return nil
	}

	prom, err := p.getAvailableLuckyWheelPromotion(ctx, userResp.User.CompanyId, createTime)
	if err != nil {
		logx.WithContext(ctx).Errorf("getAvailableLuckyWheelPromotion err: %v", err)
		return err
	}
	join, startTime := p.validateUserJoinPromotionStartTime(ctx, userResp.User, &prom.Promotion)
	if !join {
		logx.WithContext(ctx).Infof("user:%d is not suitable for prom:%v", userId, prom)
		return nil
	}
	//到这里的用户都是参与状态的
	//获取用户的流水
	userAmountFlow, withdrawRequireAmountFlow, err := p.getUserWithdrawAmountFlow(ctx, userId, prom.PromotionId, currency)
	if err != nil {
		return err
	}
	if withdrawRequireAmountFlow.GreaterThan(decimal.Zero) {
		logx.WithContext(ctx).Infof("user:%d withdraw require amount flow is not reached: %d", userId, withdrawRequireAmountFlow.IntPart())
		return nil
	}
	//获取用户累计充值
	depositAmount, err := p.getUserDepositAmount(ctx, userId, startTime, currency)
	if err != nil {
		return err
	}
	condCurrencies := p.getMeetLuckyWheelCondCurrencies(ctx, depositAmount, userAmountFlow, prom)
	err = p.updateUserSpinTimesRecord(ctx, prom.PromotionId, userId, condCurrencies)
	if err != nil {
		return err
	}

	return nil
}

func (p *MQSubHandler) getUserWithdrawAmountFlow(ctx context.Context, userId, promotionId int64, currency string) (*model.UserAmountFlow, decimal.Decimal, error) {
	userAmountFlow, err := p.svcCtx.Dao.UserAmountFlowDao().GetByModel(ctx, &model.UserAmountFlow{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logx.WithContext(ctx).Errorf("UserAmountFlowDao GetByModel: %v", err)
		return nil, decimal.Decimal{}, err
	}

	//获取用户钱包的 提款尚欠流水 和 流水计算的初始值
	financeClient := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn())
	req := &finance.ListUserWalletRequest{
		UserId:   userId,
		Currency: currency,
		Type:     finance.WalletType_Cash,
		ForceDB:  true,
	}
	wallets, err := financeClient.ListUserWallet(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("finance.BatchListUserWallet rpc error: %v", err)
		return nil, decimal.Decimal{}, err
	}
	if wallets.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("finance.BatchListUserWallet rpc failed: %v", err)
		return nil, decimal.Decimal{}, errors.Errorf("finance.BatchListUserWallet rpc failed: %v", wallets.BaseResp)
	}
	if len(wallets.WalletList) == 0 {
		logx.WithContext(ctx).Errorf("finance.BatchListUserWallet can't find user wallet: %v", req)
		return nil, decimal.Decimal{}, errors.Errorf("finance.BatchListUserWallet can't find user wallet: %v", req)
	}
	exactlyAmountFlow, _ := decimal.NewFromString(wallets.WalletList[0].ExactlyAmountFlow)
	totalRequireAmountFlow, _ := decimal.NewFromString(wallets.WalletList[0].TotalRequireAmountFlow)
	totalAmountFlow, _ := decimal.NewFromString(wallets.WalletList[0].TotalAmountFlow)
	if userAmountFlow.Id == 0 {
		userAmountFlow.PromotionAmountFlow = decimal.Zero.Sub(exactlyAmountFlow)
		userAmountFlow.WithdrawAmountFlow = totalRequireAmountFlow.Sub(totalAmountFlow)
		err = p.svcCtx.Dao.UserAmountFlowDao().Save(ctx, userAmountFlow)
		if err != nil && !utils.IsDuplicateKeyError(err) {
			return nil, decimal.Decimal{}, err
		}
		userAmountFlow.PromotionAmountFlow = decimal.Zero
	} else {
		userAmountFlow.PromotionAmountFlow = userAmountFlow.PromotionAmountFlow.Add(exactlyAmountFlow)
	}
	//返回的 userAmountFlow.PromotionAmountFlow 只用作统计用，不要save或update
	return userAmountFlow, totalRequireAmountFlow.Sub(totalAmountFlow), nil
}

func (p *MQSubHandler) validateUserJoinPromotionStartTime(ctx context.Context, user *users.User, prom *model.Promotion) (bool, int64) {
	if user.CreateTime > prom.MemberCreateEnd || user.CreateTime < prom.MemberCreateStart {
		logx.WithContext(ctx).Errorf("user: %d is not suitable for prom: %d", user.Id, prom.Id)
		return false, 0
	}

	if prom.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		//查找用户是否主动参与了活动
		record, err := p.svcCtx.Dao.UserJoinRecordDao().Get(ctx, user.Id, db.PromotionIdScope(prom.Id))
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logx.WithContext(ctx).Errorf("dao.UserJoinRecordDao().List error(%v)", err)
			return false, 0
		}
		if record.QuitTime != 0 || record.CompleteTime != 0 {
			logx.WithContext(ctx).Infof("user:%d is not joined this promotion, quit:%d, complete:%d", user.Id, record.QuitTime, record.CompleteTime)
			return false, 0
		}

		return true, record.JoinTime
	}

	if user.CreateTime > prom.EventStart {
		return true, user.CreateTime
	}

	return true, prom.EventStart
}

func (p *MQSubHandler) getUserDepositAmount(ctx context.Context, userId, startTime int64, currency string) (decimal.Decimal, error) {
	//获取充值的总额
	cashFlowClient := cashFlow.NewCashFlowClient(p.svcCtx.CashFlowCli.Conn())
	req := &cashFlow.SumAmountForUserDepositRequest{
		UserId:          userId,
		Currency:        currency,
		CreateTimeStart: startTime,
		CreateTimeEnd:   time.Now().UnixMilli(),
	}
	depositAmountResp, err := cashFlowClient.SumAmountForUserDeposit(ctx, req)
	if err != nil {
		logx.WithContext(ctx).Errorf("cashFlowClient.SumAmountForUserDeposit rpc error: %v", err)
		return decimal.Zero, err
	}
	if depositAmountResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("cashFlowClient.SumAmountForUserDeposit rpc failed: %v", err)
		return decimal.Zero, errors.New(depositAmountResp.BaseResp.Message)
	}

	return decimal.NewFromString(depositAmountResp.Sum)
}

func (p *MQSubHandler) LuckyWheelDisbursementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		if err != nil {
			go func() {
				p.retry(TopicLuckyWheelDisbursement, TopicLuckyWheelDisbursementDied, event, err)
			}()
		}
		_ = event.Ack()
	}()

	var receiveData PromotionDisbursementSync
	if err = json.Unmarshal(event.Message().Body, &receiveData); err != nil {
		logx.WithContext(ctx).Errorf("json parse err(%+v)", err)
		return nil
	}

	logx.WithContext(ctx).Infof("LuckyWheelDisbursementHandler receive promotion disbursement(%+v)", receiveData)

	txn, err := p.svcCtx.Dao.PromotionTransactionDao().Get(ctx, receiveData.TransactionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion transaction err(%+v)", err)
		return
	}

	luckyWheelPromotion, err := p.svcCtx.Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, txn.PromotionId)
	if err != nil {
		logx.WithContext(ctx).Errorf("get promotion err(%+v)", err)
		return
	}

	var reward *model.LuckyWheelPrize
	for _, prize := range luckyWheelPromotion.LuckyWheelPrizeList {
		if prize.Id == txn.ConditionCurrencyId {
			reward = &prize
			break
		}
	}
	if reward == nil {
		logx.WithContext(ctx).Errorf("lucky wheel prize not found (%+v)", txn)
		return
	}

	return p.grantPromotionBonus(ctx, grantPromotionBonusArgs{
		PromTransaction:            txn,
		Currency:                   reward.Currency,
		UserId:                     txn.UserId,
		PromotionAmount:            txn.Amount,
		PromotionRequireAmountFlow: txn.Amount.Mul(reward.PromotionRequireAmountFlowMultiplier),
		PromotionType:              int32(promotion.PromotionType_PromotionTypeLuckyWheel),
		Promotion:                  &luckyWheelPromotion.Promotion,
	})
}
