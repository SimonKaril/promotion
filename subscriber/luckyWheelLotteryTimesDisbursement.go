package subscriber

import (
	"context"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	pUtils "git.168tzi.com/cash/promotion/utils"
	"github.com/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"gorm.io/gorm"
	"time"
)

func (p *MQSubHandler) processLuckyWheelPromotion(ctx context.Context, currency string, userId, createTime int64) error {
	logx.WithContext(ctx).Infof("start process lucky wheel promotion userId: %d, createTime: %d, currency: %s", userId, createTime, currency)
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
		logx.WithContext(ctx).Infof("user type is not member: %d", userResp.User.Id)
		return nil
	}
	companyResp, err := users.NewUsersClient(p.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userResp.User.CompanyId})
	if err != nil {
		logx.WithContext(ctx).Errorf("get companyResp user info err(%+v)", err)
		return err
	}
	if companyResp.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("get user info err(%+v)", companyResp.BaseResp)
		return errors.Errorf("get user info err(%+v)", companyResp.BaseResp)
	}

	prom, err := p.getAvailableLuckyWheelPromotion(ctx, userResp.User.CompanyId, createTime)
	if err != nil {
		logx.WithContext(ctx).Errorf("getAvailableLuckyWheelPromotion err: %v", err)
		return err
	}
	if prom == nil {
		return nil
	}
	join, startTime := p.validateUserJoinPromotionStartTime(ctx, userResp.User, &prom.Promotion)
	if !join {
		logx.WithContext(ctx).Infof("user:%d is not suitable for prom:%v", userId, prom)
		return nil
	}
	//到这里的用户都是参与状态的
	//获取用户的流水
	userAmountFlow, withdrawRequireAmountFlow, totalAmountFlow, err := p.getUserWithdrawAmountFlow(ctx, userId, prom.PromotionId, startTime, currency)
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

	redisLock, err := pUtils.AcquireLockUserForGrantLuckyLotteryTimes(p, ctx, prom.PromotionId, userId)
	if err != nil {
		logx.WithContext(ctx).Errorf("try to get promotion:%d, AcquireLockForGrantLuckyLotteryTimes error(%v)", prom.PromotionId, err)
		return err
	}
	defer pUtils.Unlock(ctx, redisLock)

	condCurrencies, err := p.getMeetLuckyWheelCondCurrencies(ctx, depositAmount, totalAmountFlow, userAmountFlow, prom)
	if err != nil {
		return err
	}
	err = p.updateUserSpinTimesRecord(ctx, prom.PromotionId, userId, condCurrencies, companyResp.CompanyExtra.Timezone)
	if err != nil {
		return err
	}

	return nil
}

func (p *MQSubHandler) getUserWithdrawAmountFlow(ctx context.Context, userId, promotionId, startTime int64, currency string) (*model.UserAmountFlow, decimal.Decimal, decimal.Decimal, error) {
	var (
		wallets       *finance.ListUserWalletResponse
		sumAmountFlow *finance.SumUserAmountFlowResponse
		err           error
	)

	userAmountFlow, err := p.svcCtx.Dao.UserAmountFlowDao().GetByModel(ctx, &model.UserAmountFlow{
		UserId:      userId,
		PromotionId: promotionId,
		Currency:    currency,
	})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logx.WithContext(ctx).Errorf("UserAmountFlowDao GetByModel: %v", err)
		return nil, decimal.Decimal{}, decimal.Decimal{}, err
	}

	err = mr.Finish(func() error {
		financeClient := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn())
		//获取用户钱包的 提款尚欠流水 和 流水计算的初始值
		req := &finance.ListUserWalletRequest{
			UserId:   userId,
			Currency: currency,
			Type:     finance.WalletType_Cash,
			ForceDB:  true,
		}
		wallets, err = financeClient.ListUserWallet(ctx, req)
		if err != nil {
			logx.WithContext(ctx).Errorf("finance.BatchListUserWallet rpc error: %v", err)
			return err
		}
		return nil
	}, func() error {
		financeClient := finance.NewFinanceClient(p.svcCtx.FinanceCli.Conn())
		sumAmountFlow, err = financeClient.SumUserAmountFlow(ctx, &finance.SumUserAmountFlowRequest{
			UserId:    userId,
			Currency:  currency,
			StartTime: startTime,
			EndTime:   time.Now().UnixMilli(),
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("finance.SumUserAmountFlow rpc error: %v", err)
			return err
		}
		return nil
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("getUserWithdrawAmountFlow finance rpc error: %v", err)
		return nil, decimal.Decimal{}, decimal.Decimal{}, err
	}
	if wallets.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("finance.BatchListUserWallet rpc failed: %v", err)
		return nil, decimal.Decimal{}, decimal.Decimal{}, errors.Errorf("finance.BatchListUserWallet rpc failed: %v", wallets.BaseResp)
	}
	if sumAmountFlow == nil || sumAmountFlow.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("finance.SumUserAmountFlow rpc failed: %v", err)
		return nil, decimal.Decimal{}, decimal.Decimal{}, errors.Errorf("finance.SumUserAmountFlow rpc failed: %v", sumAmountFlow.BaseResp)
	}
	if len(wallets.WalletList) == 0 {
		logx.WithContext(ctx).Errorf("finance.BatchListUserWallet can't find user wallet: %d, %s", userId, currency)
		return nil, decimal.Decimal{}, decimal.Decimal{}, errors.Errorf("finance.BatchListUserWallet can't find user wallet: %d, %s", userId, currency)
	}
	walletTotalRequireAmountFlow, _ := decimal.NewFromString(wallets.WalletList[0].TotalRequireAmountFlow)
	walletTotalAmountFlow, _ := decimal.NewFromString(wallets.WalletList[0].TotalAmountFlow)
	totalAmountFlow, _ := decimal.NewFromString(sumAmountFlow.TotalAmountFlow)
	if userAmountFlow.Id == 0 {
		userAmountFlow.UserId = userId
		userAmountFlow.PromotionId = promotionId
		userAmountFlow.Currency = currency
		userAmountFlow.WithdrawAmountFlow = walletTotalRequireAmountFlow.Sub(walletTotalAmountFlow)
		err = p.svcCtx.Dao.UserAmountFlowDao().Save(ctx, userAmountFlow)
		if err != nil && !utils.IsDuplicateKeyError(err) {
			return nil, decimal.Decimal{}, decimal.Decimal{}, err
		}
	}
	//返回的 userAmountFlow.PromotionAmountFlow 只用作统计用，不要save或update
	return userAmountFlow, walletTotalRequireAmountFlow.Sub(walletTotalAmountFlow), totalAmountFlow.Add(userAmountFlow.WithdrawAmountFlow), nil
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

	if depositAmountResp.Sum == "" {
		return decimal.Zero, nil
	}

	return decimal.NewFromString(depositAmountResp.Sum)
}

func (p *MQSubHandler) getMeetLuckyWheelCondCurrencies(ctx context.Context, depositAmount, totalAmountFlow decimal.Decimal, userAmountFlow *model.UserAmountFlow, prom *model.LuckyWheelPromotion) ([]*model.LuckyWheelConditionCurrency, error) {
	currencyToCondCurrencies := getLuckyWheelLotteryTimesAward(prom)
	condCurrencies, ok := currencyToCondCurrencies[userAmountFlow.Currency]
	if !ok {
		logx.WithContext(ctx).Infof("can't find condCurrency for user: %d, promotion: %d, currency: %s", userAmountFlow.UserId, userAmountFlow.PromotionId, userAmountFlow.Currency)
		return nil, nil
	}

	passCondCurrencies := make([]*model.LuckyWheelConditionCurrency, 0)
	for _, condCurrency := range condCurrencies {
		logx.WithContext(ctx).Infof("condCurrency: %+v, depositAmount: %s, totalAmountFlow: %s", *condCurrency, depositAmount.String(), totalAmountFlow.String())
		//检查 累计充值要求
		if condCurrency.TotalAmountRequire.GreaterThanOrEqual(depositAmount) {
			continue
		}
		// 检查 流水要求
		if condCurrency.TotalFlowAmountRequire.GreaterThan(totalAmountFlow) {
			continue
		}

		//不需要检查 提款流水要求，在外层已检查过
		//还要检查是否detailRecord已经发放过该奖励了，如果发放过就不在发放, 查詢的次數太多，加入到redis中
		exist, err := p.svcCtx.Cache.LuckyWheelCache().ExistLotteryTimesGiftUniqueKey(ctx, prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
		if err == nil && exist {
			logx.WithContext(ctx).Infof("ExistLotteryTimesGiftUniqueKey: %d %d %d %d", prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
			continue
		}
		exist, err = p.svcCtx.Dao.UserSpinTimesRecordDetailDao().Exist(ctx, &model.UserSpinTimesRecordDetail{
			UserId:              userAmountFlow.UserId,
			PromotionId:         prom.PromotionId,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
		})
		if err != nil {
			logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.Exist failed:%v", err)
			continue
		}
		if exist {
			logx.WithContext(ctx).Infof("UserSpinTimesRecordDetailDao.Exist: %d %d %d %d", prom.PromotionId, userAmountFlow.UserId, condCurrency.ConditionId, condCurrency.Id)
			continue
		}
		cond := condCurrency
		passCondCurrencies = append(passCondCurrencies, cond)
	}

	return passCondCurrencies, nil
}

func (p *MQSubHandler) updateUserSpinTimesRecord(ctx context.Context, promotionId, userId int64, condCurrencies []*model.LuckyWheelConditionCurrency, timezone string) error {
	if len(condCurrencies) == 0 {
		logx.WithContext(ctx).Infof("UserSpinTimesRecord: no condition currencies")
		return nil
	}
	currency := condCurrencies[0].Currency
	//检查是否今日已有 user_spin_times_record, 没有则创建, 有就更新
	record, err := p.svcCtx.Dao.LuckWheelPrizeDao().GetTodayUserSpinTimesRecord(ctx, nil, userId, promotionId, currency, timezone)
	if err != nil {
		return err
	}

	createRecordDetails := make([]*model.UserSpinTimesRecordDetail, 0, len(condCurrencies))
	var giftTimes int32
	for _, condCurrency := range condCurrencies {
		giftTimes += int32(condCurrency.PromotionStable.IntPart())
		m := model.UserSpinTimesRecordDetail{
			UserId:              userId,
			PromotionId:         promotionId,
			Currency:            currency,
			ConditionId:         condCurrency.ConditionId,
			ConditionCurrencyId: condCurrency.Id,
			Times:               int32(condCurrency.PromotionStable.IntPart()),
			OperationType:       int32(promotion.LuckyWheelLotteryTimesOperation_LuckyWheelLotteryTimesOperationSystem),
		}
		createRecordDetails = append(createRecordDetails, &m)
	}
	logx.WithContext(ctx).Infof("userId: %d in promotion: %d get %d(%d) lottery times", userId, promotionId, giftTimes, record.ResidueTimes)
	record.SystemGiftTimes += giftTimes
	record.ResidueTimes += giftTimes
	//更新數據庫
	recordDao := p.svcCtx.Dao.UserSpinTimesRecordDao()
	detailRecordDao := p.svcCtx.Dao.UserSpinTimesRecordDetailDao()
	err = p.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			err = recordDao.Save(ctx, record)
			if err != nil {
				logx.WithContext(ctx).Errorf("recordDao.Save(updateRecords...) error:%v", err)
				return err
			}
			return nil
		},
		func() error {
			err = detailRecordDao.Create(ctx, createRecordDetails...)
			if err != nil {
				logx.WithContext(ctx).Errorf("detailRecordDao.Create(createRecordDetails...) error:%v", err)
				return err
			}
			for _, record := range createRecordDetails {
				err = p.svcCtx.Cache.LuckyWheelCache().SetLotteryTimesGiftUniqueKey(ctx, record.PromotionId, record.UserId, record.ConditionId, record.ConditionCurrencyId)
				if err != nil {
					logx.WithContext(ctx).Errorf("LuckyWheelCache.SetLotteryTimesGiftUniqueKey failed:%v", err)
					return err
				}
			}

			return nil
		},
	})
	if err != nil {
		return err
	}

	return nil
}
