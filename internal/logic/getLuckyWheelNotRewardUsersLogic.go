package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/mr"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetLuckyWheelNotRewardUsersLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}
type LuckyWheelLotteryTimesCond struct {
	UserCurrencyDepositMap             map[int64]map[string]int64
	UserCurrencyWithdrawTotalFlowMap   map[int64]map[string]int64
	UserCurrencyPromotionFlowMap       map[int64]map[string]int64
	UserCurrencyInitialWithdrawFlowMap map[int64]map[string]int64
}

const (
	meetWithdrawAmountFlow    = 1
	notMeetWithdrawAmountFlow = 0
)

func newLuckyWheelLotteryTimesCond() *LuckyWheelLotteryTimesCond {
	return &LuckyWheelLotteryTimesCond{
		UserCurrencyDepositMap:             make(map[int64]map[string]int64),
		UserCurrencyWithdrawTotalFlowMap:   make(map[int64]map[string]int64),
		UserCurrencyPromotionFlowMap:       make(map[int64]map[string]int64),
		UserCurrencyInitialWithdrawFlowMap: make(map[int64]map[string]int64),
	}
}

func NewGetLuckyWheelNotRewardUsersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLuckyWheelNotRewardUsersLogic {
	return &GetLuckyWheelNotRewardUsersLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetLuckyWheelNotRewardUsersLogic) GetLuckyWheelNotRewardUsers(in *promotion.GetLuckyWheelNotRewardUsersRequest) (*promotion.GetLuckyWheelNotRewardUsersResponse, error) {
	res := &promotion.GetLuckyWheelNotRewardUsersResponse{BaseResp: successResp()}

	notRewardUsers, err := getLuckyWheelNotRewardUsers(l.ctx, l.svcCtx, in.UserIds)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorSystem, svcErr.ErrorSystemTxt)
		return res, nil
	}
	res.Items = notRewardUsers

	return res, nil
}

func getLuckyWheelNotRewardUsers(ctx context.Context, svcCtx *svc.ServiceContext, page []int64) ([]*promotion.LuckyWheelNotRewardUser, error) {
	//获取当前正在进行中的转盘活动
	promotions, _, err := svcCtx.Dao.PromotionDao().List(ctx,
		db.EventTimeScope(time.Now().UnixMilli()),
		db.DisabledScope(false),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeLuckyWheel)))
	if err != nil {
		logx.WithContext(ctx).Errorf("PromotionDao.List err: %v", err)
		return nil, err
	}
	if len(promotions) == 0 {
		logx.WithContext(ctx).Errorf("can't find available lucky wheel promotion err: %v", err)
		return nil, nil
	}
	promotionIds := make([]int64, 0, len(promotions))
	for _, prom := range promotions {
		promotionIds = append(promotionIds, prom.Id)
	}
	//获取到所有参与过活动的用户ID
	promIdToUserAmountFlows, err := getAllUsersJoinedLuckyWheelPromotion(ctx, svcCtx, promotionIds, page)
	if err != nil {
		return nil, err
	}
	userIds := make([]int64, 0)
	for _, m := range promIdToUserAmountFlows {
		for _, u := range m {
			userIds = append(userIds, u.UserId)
		}
	}
	userIds = utils.UniqueSlice(userIds)

	userClient := users.NewUsersClient(svcCtx.UsersCli.Conn())
	userList, err := userClient.ListUser(ctx, &users.ListUserRequest{UserId: userIds})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId err: %v", err)
		return nil, err
	}

	luckyWheelPromotions, err := svcCtx.Dao.LuckyWheelPromotionDao().ListByPromotionIds(ctx, promotionIds)
	if err != nil {
		logx.WithContext(ctx).Errorf("GetByPromotionId err: %v", err)
		return nil, err
	}
	promotionIdToUsers := make(map[int64][]*users.User)
	needQueryLuckyWheelPromotions := make([]model.LuckyWheelPromotion, 0)
	for _, luckyWheelPromotion := range luckyWheelPromotions {
		luckyWheelPromotion := luckyWheelPromotion
		for _, u := range userList.UserList {
			u := u
			if _, ok := promotionIdToUsers[luckyWheelPromotion.Promotion.Id]; !ok {
				promotionIdToUsers[luckyWheelPromotion.Promotion.Id] = make([]*users.User, 0)
			}
			if luckyWheelPromotion.Promotion.CompanyId == u.CompanyId {
				promotionIdToUsers[luckyWheelPromotion.Promotion.Id] = append(promotionIdToUsers[luckyWheelPromotion.Promotion.Id], u)
			}
		}
		//如果该进行中的转盘活动有要查询的用户则加入待查列表
		if len(promotionIdToUsers[luckyWheelPromotion.Promotion.Id]) > 0 {
			needQueryLuckyWheelPromotions = append(needQueryLuckyWheelPromotions, luckyWheelPromotion)
		}
	}

	notRewardUsers := make([]*promotion.LuckyWheelNotRewardUser, 0)
	for _, luckyWheelPromotion := range needQueryLuckyWheelPromotions {
		luckyWheelPromotion := luckyWheelPromotion
		promUserIds := make([]int64, 0)
		for _, u := range promotionIdToUsers[luckyWheelPromotion.PromotionId] {
			promUserIds = append(promUserIds, u.Id)
		}
		userAmountFlows := promIdToUserAmountFlows[luckyWheelPromotion.PromotionId]
		if len(userAmountFlows) == 0 {
			logx.WithContext(ctx).Infof("promotion:%d has no user to query", luckyWheelPromotion.PromotionId)
			continue
		}
		userIdCurrencyMap := make(map[int64]map[string]struct{})
		for _, userAmountFlow := range userAmountFlows {
			if _, ok := userIdCurrencyMap[userAmountFlow.UserId]; !ok {
				userIdCurrencyMap[userAmountFlow.UserId] = make(map[string]struct{})
			}
			userIdCurrencyMap[userAmountFlow.UserId][userAmountFlow.Currency] = struct{}{}
		}

		notRewardConditions, err := getNotRewardCondition(ctx, svcCtx, &luckyWheelPromotion, userIdCurrencyMap)
		if err != nil {
			logx.WithContext(ctx).Errorf("getNotRewardCondition err: %v", err)
			continue
		}
		for userId, m := range notRewardConditions {
			for cur, conditions := range m {
				for _, cond := range conditions {
					notRewardUsers = append(notRewardUsers, &promotion.LuckyWheelNotRewardUser{
						CompanyId:           promotionIdToUsers[luckyWheelPromotion.PromotionId][0].CompanyId,
						PromotionId:         luckyWheelPromotion.PromotionId,
						UserId:              userId,
						ConditionCurrencyId: cond.Id,
						Times:               cond.PromotionStable.IntPart(),
						Currency:            cur,
					})
				}
			}
		}
	}

	return notRewardUsers, nil
}

func getAllUsersJoinedLuckyWheelPromotion(ctx context.Context, svcCtx *svc.ServiceContext, promotionIds []int64, page []int64) (map[int64][]*model.UserAmountFlow, error) {
	userAmountFlows, err := svcCtx.Dao.UserAmountFlowDao().ListByPromotionIds(ctx, promotionIds, db.AscOrder("id"), db.PaginationScope(int((page[0]-1)*page[1]), int(page[1])))
	if err != nil {
		logx.WithContext(ctx).Errorf("UserAmountFlowDao().ListByPromotionIds err: %v", err)
		return nil, err
	}
	promIdToUserAmountFlow := make(map[int64][]*model.UserAmountFlow)
	for _, userAmountFlow := range userAmountFlows {
		item := userAmountFlow
		if _, ok := promIdToUserAmountFlow[item.PromotionId]; !ok {
			promIdToUserAmountFlow[item.PromotionId] = make([]*model.UserAmountFlow, 0)
		}
		promIdToUserAmountFlow[item.PromotionId] = append(promIdToUserAmountFlow[userAmountFlow.PromotionId], &item)
	}

	return promIdToUserAmountFlow, nil
}

func getNotRewardCondition(ctx context.Context, svcCtx *svc.ServiceContext, prom *model.LuckyWheelPromotion, userIdCurrencyMap map[int64]map[string]struct{}) (map[int64]map[string][]*model.LuckyWheelConditionCurrency, error) {
	logx.WithContext(ctx).Infof("getNotRewardCondition prom: %v userIdToCurrencyMap: %v", prom, userIdCurrencyMap)
	luckWheelCond, err := getUsersLuckyWheelCondition(ctx, svcCtx, userIdCurrencyMap, prom)
	if err != nil {
		logx.WithContext(ctx).Errorf("try to get promotion:%d, getUsersLuckyWheelCondition error(%v)", prom.PromotionId, err)
		return nil, err
	}

	userIds := make([]int64, 0, len(userIdCurrencyMap))
	for uId, _ := range userIdCurrencyMap {
		userIds = append(userIds, uId)
	}

	condCurrency := getLuckyWheelLotteryTimesAward(prom)
	//循环检查每个用户是否满足要求并发放抽奖次数
	notRewardCondition := getMeetUserCurrencyCondition(ctx, svcCtx, prom.PromotionId, condCurrency, userIdCurrencyMap, luckWheelCond)

	return notRewardCondition, nil
}

func getUsersLuckyWheelCondition(ctx context.Context, svcCtx *svc.ServiceContext, userIdCurrencyMap map[int64]map[string]struct{}, prom *model.LuckyWheelPromotion) (*LuckyWheelLotteryTimesCond, error) {
	logx.WithContext(ctx).Infof("getUsersLuckyWheelCondition userIdCurrencyMap: %v prom: %v", userIdCurrencyMap, prom)
	luckyWheelCond := newLuckyWheelLotteryTimesCond()
	userIds := make([]int64, 0, len(userIdCurrencyMap))
	for uId := range userIdCurrencyMap {
		userIds = append(userIds, uId)
	}
	//检查用户是否能参与该活动
	if prom.Promotion.Join == promotion.PromotionJoinType_PromotionJoinTypeManual {
		// 检查是否参与此活动并且非退出非完成
		records, err := svcCtx.Dao.UserJoinRecordDao().ListByUserIds(ctx, userIds, db.PromotionIdScope(prom.PromotionId), db.Quit(0), db.Completed(0), db.PromotionFilterScope(
			db.EventTimeScope(time.Now().UnixMilli()),
			db.DisabledScope(false),
		))
		if err != nil {
			logx.WithContext(ctx).Errorf("UserJoinRecordDao.Get err: %v", err)
			return nil, err
		}

		userIds = userIds[:0]
		for _, record := range records {
			userIds = append(userIds, record.UserId)
		}
	}

	err := mr.Finish(
		func() error {
			//获取充值的总额
			cashFlowClient := cashFlow.NewCashFlowClient(svcCtx.CashFlowCli.Conn())
			req := &cashFlow.GetUsersDepositAmountRequest{
				Ids:       userIds,
				StartTime: prom.Promotion.EventStart,
				EndTime:   time.Now().UnixMilli(),
			}
			depositAmountResp, err := cashFlowClient.GetUsersDepositAmount(ctx, req)
			if err != nil || depositAmountResp.BaseResp.Code != svcErr.Success {
				logx.WithContext(ctx).Errorf("GetUsersDepositAmount:%d msg: %s error(%v)", depositAmountResp.BaseResp.Code, depositAmountResp.BaseResp.Message, err)
				return err
			}

			for uId, deposit := range depositAmountResp.Data {
				currencyMap, ok := userIdCurrencyMap[uId]
				if !ok {
					continue
				}
				for cur := range currencyMap {
					amount, ok := deposit.Amount[cur]
					if !ok {
						continue
					}
					amountDecimal, _ := decimal.NewFromString(amount)
					if _, ok := luckyWheelCond.UserCurrencyDepositMap[uId]; !ok {
						luckyWheelCond.UserCurrencyDepositMap[uId] = make(map[string]int64)
					}
					luckyWheelCond.UserCurrencyDepositMap[uId][cur] = amountDecimal.IntPart()
				}
			}

			return nil
		},
		func() error {
			//获取用户钱包提款的流水要求
			financeClient := finance.NewFinanceClient(svcCtx.FinanceCli.Conn())
			wallets, err := financeClient.BatchListUserWallet(ctx, &finance.BatchListUserWalletRequest{
				UserIdList: userIds,
			})
			if err != nil || wallets.BaseResp.Code != svcErr.Success {
				logx.WithContext(ctx).Errorf("FinanceClient.BatchListUserWallet:%v err:%v", wallets.BaseResp, err)
				return err
			}
			for _, wallet := range wallets.WalletList {
				totalRequireAmountFlowDecimal, _ := decimal.NewFromString(wallet.TotalRequireAmountFlow)
				totalAmountFlowDecimal, _ := decimal.NewFromString(wallet.TotalAmountFlow)
				if _, ok := luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId]; !ok {
					luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId] = make(map[string]int64)
				}
				if totalRequireAmountFlowDecimal.GreaterThan(totalAmountFlowDecimal) {
					luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId][wallet.Currency] = notMeetWithdrawAmountFlow
				} else {
					luckyWheelCond.UserCurrencyWithdrawTotalFlowMap[wallet.UserId][wallet.Currency] = meetWithdrawAmountFlow
				}
			}

			return nil
		},
		func() error {
			//获取用户当前达到的流水
			gameClient := games.NewGamesClient(svcCtx.GamesCli.Conn())
			usersBetAmount, err := gameClient.GetUsersBetAmount(ctx, &games.GetUsersBetAmountRequest{
				Ids:       userIds,
				StartTime: prom.Promotion.EventStart,
				EndTime:   time.Now().UnixMilli(),
			})
			if err != nil || usersBetAmount.BaseResp.Code != svcErr.Success {
				logx.WithContext(ctx).Errorf("gameClient.GetUsersBetAmount: %v err:%v", usersBetAmount.BaseResp, err)
				return err
			}
			for userId, item := range usersBetAmount.Data {
				for currency, amount := range item.Amount {
					amountDecimal, _ := decimal.NewFromString(amount)
					if _, ok := luckyWheelCond.UserCurrencyPromotionFlowMap[userId]; !ok {
						luckyWheelCond.UserCurrencyPromotionFlowMap[userId] = make(map[string]int64)
					}
					luckyWheelCond.UserCurrencyPromotionFlowMap[userId][currency] = amountDecimal.IntPart()
				}
			}

			userAmountFlows, err := svcCtx.Dao.UserAmountFlowDao().ListByUserIdsAndPromotion(ctx, userIds, prom.PromotionId)
			if err != nil {
				logx.WithContext(ctx).Errorf("UserAmountFlowDao.ListByUserIdAndPromotion err:%v", err)
				return err
			}
			for _, u := range userAmountFlows {
				if _, ok := luckyWheelCond.UserCurrencyInitialWithdrawFlowMap[u.UserId]; !ok {
					luckyWheelCond.UserCurrencyInitialWithdrawFlowMap[u.UserId] = make(map[string]int64)
				}
				luckyWheelCond.UserCurrencyInitialWithdrawFlowMap[u.UserId][u.Currency] = u.WithdrawAmountFlow.IntPart()
			}

			return nil
		},
	)

	if err != nil {
		return luckyWheelCond, err
	}

	return luckyWheelCond, nil
}

func getLuckyWheelLotteryTimesAward(prom *model.LuckyWheelPromotion) map[string][]*model.LuckyWheelConditionCurrency {
	result := make(map[string][]*model.LuckyWheelConditionCurrency)
	for _, cond := range prom.LuckyWheelConditionList {
		for _, condCurrency := range cond.CurrencyAmountInfo {
			condCurrency := condCurrency
			if _, ok := result[condCurrency.Currency]; !ok {
				result[condCurrency.Currency] = make([]*model.LuckyWheelConditionCurrency, 0, len(cond.CurrencyAmountInfo))
			}

			result[condCurrency.Currency] = append(result[condCurrency.Currency], &condCurrency)
		}
	}

	return result
}

func isLuckyWheelCondMeet(ctx context.Context, svcCtx *svc.ServiceContext, uId int64, cur string, promotionId int64, luckWheelCond *LuckyWheelLotteryTimesCond, condCurrency *model.LuckyWheelConditionCurrency) (pass bool) {
	logx.WithContext(ctx).Infof("isLuckyWheelCondMeet uid: %d, cur: %s, promotionId: %d, luckWheelCond: %v", uId, cur, promotionId, luckWheelCond)
	pass = false
	//检查 累计充值要求
	currencyToDepositAmount, ok := luckWheelCond.UserCurrencyDepositMap[uId]
	if !ok {
		logx.WithContext(ctx).Infof("luckyWheelCond.UserCurrencyDepositMap:%d not found", uId)
		return
	}
	depositAmount, ok := currencyToDepositAmount[cur]
	if !ok {
		logx.WithContext(ctx).Infof("luckyWheelCond.UserCurrencyDepositMap:%d-%s not found", uId, cur)
		return
	}
	if condCurrency.TotalAmountRequire.IntPart() > depositAmount {
		logx.WithContext(ctx).Infof("luckyWheelCond.UserCurrencyDepositMap:%d-%s depositAmount:%d(%d) not meet", uId, cur, depositAmount, condCurrency.TotalAmountRequire.IntPart())
		return
	}
	//检查 提款流水要求
	currencyToWithdrawTotalFlowAmount, ok := luckWheelCond.UserCurrencyWithdrawTotalFlowMap[uId]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyWithdrawTotalFlowMap:%d not found", uId)
		return
	}
	meet, ok := currencyToWithdrawTotalFlowAmount[cur]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyWithdrawTotalFlowMap:%d-%s not found", uId, cur)
		return
	}
	if meet == notMeetWithdrawAmountFlow {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyWithdrawTotalFlowMap:%d-%s withdrawAmountFlow:%d not meet", uId, cur, meet)
		return
	}
	// 检查 流水要求
	currencyToWithdrawInitialFlowAmount, ok := luckWheelCond.UserCurrencyInitialWithdrawFlowMap[uId]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyInitialWithdrawFlowMap:%d not found", uId)
		return
	}
	currencyToPromotionFlowAmount, ok := luckWheelCond.UserCurrencyPromotionFlowMap[uId]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyPromotionFlowMap:%d not found", uId)
		return
	}
	withdrawInitialAmount, ok := currencyToWithdrawInitialFlowAmount[cur]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyInitialWithdrawFlowMap:%d-%s not found", uId, cur)
		return
	}
	promotionFlowAmount, ok := currencyToPromotionFlowAmount[cur]
	if !ok {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyPromotionFlowMap:%d-%s not found", uId, cur)
		return
	}

	if promotionFlowAmount+withdrawInitialAmount < condCurrency.TotalFlowAmountRequire.IntPart() {
		logx.WithContext(ctx).Infof("luckWheelCond.UserCurrencyFlow:%d-%s promotionFlowAmount:%d withdrawInitialAmount:%d totalFlowAmountRequire:%d", uId, cur, promotionFlowAmount, withdrawInitialAmount, condCurrency.TotalFlowAmountRequire.IntPart())
		return
	}

	exist, err := svcCtx.Dao.UserSpinTimesRecordDetailDao().Exist(ctx, &model.UserSpinTimesRecordDetail{
		UserId:              uId,
		PromotionId:         promotionId,
		ConditionId:         condCurrency.ConditionId,
		ConditionCurrencyId: condCurrency.Id,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("UserSpinTimesRecordDetailDao.Exist failed:%v", err)
		return
	}
	logx.WithContext(ctx).Infof("luckWheelCond.UserSpinTimesRecordDetail:%v, query userId: %d promId: %d conditionId: %d conditionCurrencyId: %d", exist, uId, promotionId, condCurrency.Id, condCurrency.ConditionId)
	return exist == false
}

func getMeetUserCurrencyCondition(ctx context.Context, svcCtx *svc.ServiceContext, promotionId int64, condCurrency map[string][]*model.LuckyWheelConditionCurrency, userIdToCurrencyMap map[int64]map[string]struct{}, luckWheelCond *LuckyWheelLotteryTimesCond) map[int64]map[string][]*model.LuckyWheelConditionCurrency {
	logx.WithContext(ctx).Infof("getMeetUserCurrencyCondition promotionId: %d, condCurrency: %v, userIdToCurrencyMap: %v, luckWheelCond: %v", promotionId, condCurrency, userIdToCurrencyMap, luckWheelCond)
	// 找到已满足优惠条件的用户
	meetUserCurrencyCondition := make(map[int64]map[string][]*model.LuckyWheelConditionCurrency)
	for uId, m := range userIdToCurrencyMap {
		for cur := range m {
			condCurrencies, ok := condCurrency[cur]
			if !ok {
				continue
			}
			for _, c := range condCurrencies {
				c := c
				if !isLuckyWheelCondMeet(ctx, svcCtx, uId, cur, promotionId, luckWheelCond, c) {
					continue
				}
				if _, ok := meetUserCurrencyCondition[uId]; !ok {
					meetUserCurrencyCondition[uId] = make(map[string][]*model.LuckyWheelConditionCurrency)
				}
				if _, ok := meetUserCurrencyCondition[uId][cur]; !ok {
					meetUserCurrencyCondition[uId][cur] = make([]*model.LuckyWheelConditionCurrency, 0)
				}
				meetUserCurrencyCondition[uId][cur] = append(meetUserCurrencyCondition[uId][cur], c)
			}
		}
	}
	logx.WithContext(ctx).Infof("getMeetUserCurrencyCondition:%v promotionId: %d, condCurrency: %v, userIdToCurrencyMap: %v, luckWheelCond: %v", meetUserCurrencyCondition, promotionId, condCurrency, userIdToCurrencyMap, luckWheelCond)
	return meetUserCurrencyCondition
}
