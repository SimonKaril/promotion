package logic

import (
	"fmt"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"time"
)

func checkPromotionIsLegal(prom PromotionRequireFlowMultiplier, promM PromotionMode, key promotion.PromotionType) bool {
	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与，注册活动可以作为默认参与的游戏活动
	if key == promotion.PromotionType_PromotionTypeRegister && promM.GetJoinType() != promotion.PromotionJoinType_PromotionJoinTypeDefault {
		return false
	}

	if (promM.GetJoinType() == promotion.PromotionJoinType_PromotionJoinTypeManual || prom.GetPromotionRequireAmountFlowMultiplier() <= 0) && promM.GetMode() == promotion.PromotionMode_PromotionModeGame {
		return false
	}

	return true
}

func checkPromotionsStatus(l Logic, promotions []model.Promotion, userId int64) ([]*promotion.UserPromotionStat, error) {
	items := make([]*promotion.UserPromotionStat, len(promotions))

	//获取用户参加（参加过和退出的）的有效的活动
	joinedPromotions, err := l.GetSvcCtx().Dao.UserJoinRecordDao().List(l.GetCtx(), userId, db.PromotionFilterScope(db.EventTimeScope(time.Now().UnixMilli()), db.DisabledScope(false)))
	if err != nil {
		l.Errorf("GetUserPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return items, err
	}
	joinedIdToRecord := make(map[int64]*model.UserJoinRecord)
	walletExist, err := checkPromotionWalletIsExisted(l, userId)
	if err != nil {
		l.Errorf("checkPromotionWalletIsExisted failed: %+v, userId: %d", err, userId)
		return items, err
	}

	promotionIds := make([]int64, 0)
	for _, v := range joinedPromotions {
		v := v
		joinedIdToRecord[v.PromotionId] = &v
		promotionIds = append(promotionIds, v.PromotionId)
	}
	transactionCountsMap, err := getTransactionCount(l, promotionIds, userId)
	if err != nil {
		return nil, err
	}

	hasJoinedProcessingPromotion := false
	for _, v := range promotions {
		v := v
		//Todo: 这里的stat应该是已参加的活动
		stat := &promotion.UserPromotionStat{PromotionId: v.Id, PromotionTitle: v.Title}
		switch v.JoinType {
		case promotion.PromotionJoinType_PromotionJoinTypeDefault:
			status, err := checkDefaultJoinPromotionStatus(l, &v, userId, transactionCountsMap)
			if err != nil {
				l.Errorf("checkDefaultJoinPromotionStatus failed: %+v, userId: %d", err, userId)
				return items, err
			}
			stat.Status = status
		case promotion.PromotionJoinType_PromotionJoinTypeManual:
			if record, ok := joinedIdToRecord[v.Id]; ok {
				status, canQuit := checkManualJoinPromotionStatus(record, walletExist, transactionCountsMap)
				stat.Status = status
				stat.CanQuit = canQuit
				if status == promotion.PromotionStatus_PromotionStatusProcessing {
					hasJoinedProcessingPromotion = true
				}
			} else { //未参与的
				if v.Mode == promotion.PromotionMode_PromotionModeGame {
					if walletExist {
						stat.Status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
						stat.CanQuit = false
					}
					//还有种情况是 余额为0 得判断是否参加了其他的游戏活动，在下面判断
				} else {
					stat.Status = promotion.PromotionStatus_PromotionStatusCanJoin
					stat.CanQuit = false
				}
			}
		}

		items = append(items, stat)
	}

	if !walletExist {
		for i, v := range promotions {
			if v.JoinType == promotion.PromotionJoinType_PromotionJoinTypeDefault || v.Mode == promotion.PromotionMode_PromotionModeCash {
				continue
			}
			if _, ok := joinedIdToRecord[v.Id]; !ok {
				continue
			}
			if hasJoinedProcessingPromotion {
				items[i].Status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
				items[i].CanQuit = false
			} else {
				items[i].Status = promotion.PromotionStatus_PromotionStatusCanJoin
				items[i].CanQuit = false
			}
		}
	}

	return items, nil
}

func getTransactionCount(l Logic, promotionIds []int64, userId int64) (promotionIdToCountMap map[int64]int64, err error) {
	var transactionCounts []model.PromotionTransactionCountExt
	transactionCounts, err = l.GetSvcCtx().Dao.PromotionTransactionDao().Counts(l.GetCtx(),
		db.UserIdScope(userId),
		db.PromotionIdsInScope(promotionIds),
		db.Groups("promotion_id"),
		db.Selects("COUNT(*) as count"),
	)
	if err != nil {
		l.Errorf("GetTransactionCount failed: %+v, userId: %d, promotionId: %v", err, userId, promotionIds)
		return
	}

	promotionIdToCountMap = make(map[int64]int64)
	for _, tCount := range transactionCounts {
		promotionIdToCountMap[tCount.PromotionId] = tCount.Count
	}

	return
}

func checkDefaultJoinPromotionStatus(l Logic, prom *model.Promotion, userId int64, promotionIdToCountMap map[int64]int64) (status promotion.PromotionStatus, err error) {
	switch prom.Key {
	case int32(promotion.PromotionType_PromotionTypeRegister):
		status = promotion.PromotionStatus_PromotionStatusCompleted
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 首充送的完成状态
		firstDepositPromotionStatus, errs := checkFirstDepositPromotionStatus(l, prom, userId, promotionIdToCountMap)
		err = errs
		if errs != nil {
			return
		}
		status = firstDepositPromotionStatus
	case int32(promotion.PromotionType_PromotionTypeInvite), int32(promotion.PromotionType_PromotionTypeDeposit):
		////如果有任意一笔当前活动的优惠金记录，则已领取了奖励
		//transactions, errs := l.GetSvcCtx().Dao.PromotionTransactionDao().List(l.GetCtx(), model.PromotionTransaction{PromotionId: prom.Id, UserId: userId}, prom.Promotion.EventStart, prom.Promotion.EventEnd)
		//err = errs
		//if errs != nil {
		//	l.Errorf("PromotionTransactionDao GetByModel err(%+v), promotionId: %d, userId: %d key: %d", err, prom.Promotion.Id, userId, prom.Promotion.Key)
		//	return
		//}

		status = promotion.PromotionStatus_PromotionStatusProcessing
	}

	return status, nil
}

func checkPromotionWalletIsExisted(l Logic, userId int64) (bool, error) {
	wallets, err := finance.NewFinanceClient(l.GetSvcCtx().FinanceCli.Conn()).ListUserWallet(l.GetCtx(), &finance.ListUserWalletRequest{UserId: userId, Type: 3})
	if err != nil || wallets.BaseResp.Code != svcErr.Success {
		return false, fmt.Errorf("financeClient.ListUserWallet error! err(%+v) resp(%+v) userId:%d", err, wallets, userId)
	}

	if wallets.WalletList != nil {
		return true, nil
	}

	return false, nil
}

func checkManualJoinPromotionStatusOnce(l Logic, record *model.UserJoinRecord, userId int64) (status promotion.PromotionStatus, canQuit bool, err error) {
	var walletExist bool
	if record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame {
		walletExist, err = checkPromotionWalletIsExisted(l, userId)
		if err != nil {
			l.Errorf("GetWalletExist failed: %+v, userId: %d, promotionId: %v", err, userId, record.PromotionId)
			return
		}
	}

	promotionIdToCountMap, err := getTransactionCount(l, []int64{record.PromotionId}, userId)
	if err != nil {
		return 0, false, err
	}

	status, canQuit = checkManualJoinPromotionStatus(record, walletExist, promotionIdToCountMap)
	return
}

func checkManualJoinPromotionStatus(record *model.UserJoinRecord, walletExist bool, promotionIdToTransactionCountMap map[int64]int64) (status promotion.PromotionStatus, canQuit bool) {
	canQuit = false
	if record.Promotion.Key == int32(promotion.PromotionType_PromotionTypeRegister) {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}
	if record.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		return
	}

	if record.QuitTime > 0 {
		if promotionIdToTransactionCountMap[record.PromotionId] > 0 {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			return
		}

		switch record.Promotion.Mode {
		case promotion.PromotionMode_PromotionModeGame:
			if walletExist {
				status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			} else {
				status = promotion.PromotionStatus_PromotionStatusCanJoin
			}
		case promotion.PromotionMode_PromotionModeCash:
			status = promotion.PromotionStatus_PromotionStatusCanJoin
		}

		return
	}

	status = promotion.PromotionStatus_PromotionStatusProcessing
	if promotionIdToTransactionCountMap[record.PromotionId] == 0 {
		canQuit = true
	}

	return
}

func checkFirstDepositPromotionStatus(l Logic, prom *model.Promotion, userId int64, promotionIdToCountMap map[int64]int64) (status promotion.PromotionStatus, err error) {
	firstDepositPromotion, err := l.GetSvcCtx().Dao.FirstDepositPromotionDao().GetByPromotionId(l.GetCtx(), prom.Id)
	if err != nil {
		l.Errorf("FirstDepositPromotionDao GetByPromotionId err(%+v), promotionId: %d, userId: %d", err, prom.Id, userId)
		return promotion.PromotionStatus_PromotionStatusUnknown, err
	}

	var count int
	for _, cond := range firstDepositPromotion.FirstDepositPromotionConditionList {
		count += len(cond.CurrencyAmountInfoList)
	}

	status = promotion.PromotionStatus_PromotionStatusProcessing
	if firstDepositPromotion.Promotion.RequireEveryCurrency {
		if promotionIdToCountMap[prom.Id] == int64(count) {
			status = promotion.PromotionStatus_PromotionStatusCompleted
		}
		return
	}

	if promotionIdToCountMap[prom.Id] >= 1 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
	}
	return
}
