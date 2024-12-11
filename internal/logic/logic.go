package logic

import (
	"fmt"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
	"math/rand"
	"reflect"
	"time"
)

func convertConditionsToAbstract(conditions interface{}) []AbstractPromotionCondition {
	result := make([]AbstractPromotionCondition, 0)
	val := reflect.ValueOf(conditions)
	if val.Kind() != reflect.Slice {
		return result
	}
	for i := 0; i < val.Len(); i++ {
		item := val.Index(i).Interface()
		if cond, ok := item.(AbstractPromotionCondition); ok {
			result = append(result, cond)
		}
	}

	return result
}

func checkPromotionValid(conditions interface{}, prom AbstractPromotion, key promotion.PromotionType) error {

	switch key {
	case promotion.PromotionType_PromotionTypeRegister: // 注册活动必须是默认参与的活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault {
			return fmt.Errorf("register promotion must be default join. prom: %v", prom)
		}
	case promotion.PromotionType_PromotionTypeInvite: // 邀请送必须是默认参与的现金活动
		if prom.GetJoin() != promotion.PromotionJoinType_PromotionJoinTypeDefault || prom.GetMode() != promotion.PromotionMode_PromotionModeCash {
			return fmt.Errorf("invite promotion must be default join and cash mode. prom: %v", prom)
		}
	}

	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与
	if prom.GetMode() == promotion.PromotionMode_PromotionModeGame {
		//注册送可以为默认的游戏活动
		if prom.GetJoin() == promotion.PromotionJoinType_PromotionJoinTypeDefault && key != promotion.PromotionType_PromotionTypeRegister {
			return fmt.Errorf("game promotion must be manual join. prom: %v", prom)
		}

		abstractConditions := convertConditionsToAbstract(conditions)
		for _, condition := range abstractConditions {
			if condition.GetPromotionRequireAmountFlowMultiplier() <= 0 {
				return fmt.Errorf("promotion's condition requireAmountFlowMultiplier must be greater than 0. prom: %v, conditions:%v", prom, condition)

			}
		}
		//检查活动类型是否为空
		switch prom.(type) {
		case AbstractPromotionCreate:
			promCreate := prom.(AbstractPromotionCreate)
			if len(promCreate.GetGameTypes()) == 0 {
				return fmt.Errorf("promotion's gameTypes mustn not be null. prom: %v", prom)
			}
		case AbstractPromotionUpdate:
			promUpdate := prom.(AbstractPromotionUpdate)
			if len(promUpdate.GetGameTypes()) == 0 {
				return fmt.Errorf("promotion's gameTypes mustn not be null. prom: %v", prom)
			}
		}
	}

	return nil
}

var (
	MySqlError = errors.New("mysql error")
	RpcError   = errors.New("rpc error")
)

func getPromotionsStatus(l Logic, promotions []model.Promotion, userId int64) ([]*promotion.UserPromotionStat, error) {
	items := make([]*promotion.UserPromotionStat, 0, len(promotions))

	//获取用户参加（参加过和退出的）的有效的活动
	joinedPromotions, err := l.GetSvcCtx().Dao.UserJoinRecordDao().List(l.GetCtx(), userId, db.PromotionFilterScope(db.EventTimeScope(time.Now().UnixMilli()), db.DisabledScope(false)))
	if err != nil {
		l.Errorf("GetUserPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return items, MySqlError
	}
	joinedIdToRecord := make(map[int64]*model.UserJoinRecord)
	gameWalletExist, err := isPromotionGameWalletExist(l, userId)
	if err != nil {
		l.Errorf("isPromotionGameWalletExist failed: %+v, userId: %d", err, userId)
		return items, RpcError
	}

	promotionIds := make([]int64, 0)
	for _, v := range joinedPromotions {
		v := v
		joinedIdToRecord[v.PromotionId] = &v
		promotionIds = append(promotionIds, v.PromotionId)
	}
	transactionCountsMap, err := getTransactionCount(l, promotionIds, userId)
	if err != nil {
		return nil, MySqlError
	}

	isJoinedProcessingGamePromotion := false
	for _, v := range promotions {
		v := v
		stat := &promotion.UserPromotionStat{PromotionId: v.Id}
		switch v.Join {
		case promotion.PromotionJoinType_PromotionJoinTypeDefault:
			status, err := getDefaultJoinPromotionStatus(l, &v, userId, transactionCountsMap)
			if err != nil {
				return items, err
			}
			stat.Status = status
		case promotion.PromotionJoinType_PromotionJoinTypeManual:
			if record, ok := joinedIdToRecord[v.Id]; ok {
				status, canQuit := getManualJoinPromotionStatus(record, gameWalletExist, transactionCountsMap)
				stat.Status = status
				stat.CanQuit = canQuit
				if status == promotion.PromotionStatus_PromotionStatusProcessing && v.Mode == promotion.PromotionMode_PromotionModeGame {
					isJoinedProcessingGamePromotion = true
				}
			} else { //未参与的
				if v.Mode == promotion.PromotionMode_PromotionModeGame {
					if gameWalletExist {
						stat.Status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
					}
					//还有种情况是 余额为0 得判断是否参加了其他的游戏活动，在下面判断
				} else {
					stat.Status = promotion.PromotionStatus_PromotionStatusCanJoin
				}
			}
		}

		items = append(items, stat)
	}

	if !gameWalletExist {
		for i, v := range promotions {
			if v.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault || v.Mode == promotion.PromotionMode_PromotionModeCash {
				continue
			}

			if _, ok := joinedIdToRecord[v.Id]; ok {
				continue
			}

			if isJoinedProcessingGamePromotion {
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
		l.Errorf("getTransactionCount failed: %+v, userId: %d, promotionId: %v", err, userId, promotionIds)
		return
	}

	promotionIdToCountMap = make(map[int64]int64)
	for _, tCount := range transactionCounts {
		promotionIdToCountMap[tCount.PromotionId] = tCount.Count
	}

	return
}

func getDefaultJoinPromotionStatus(l Logic, prom *model.Promotion, userId int64, promotionIdToCountMap map[int64]int64) (status promotion.PromotionStatus, err error) {
	switch prom.Key {
	case int32(promotion.PromotionType_PromotionTypeRegister):
		status = promotion.PromotionStatus_PromotionStatusCompleted
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 首充送的完成状态
		firstDepositPromotionStatus, errs := getFirstDepositPromotionStatus(l, prom, userId, promotionIdToCountMap)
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

func isPromotionGameWalletExist(l Logic, userId int64) (bool, error) {
	if rand.Int()%2 == 0 {
		return false, nil
	} else {
		return true, nil
	}

	wallets, err := finance.NewFinanceClient(l.GetSvcCtx().FinanceCli.Conn()).ListUserWallet(l.GetCtx(), &finance.ListUserWalletRequest{UserId: userId, Type: 3})
	if err != nil || wallets.BaseResp.Code != svcErr.Success {
		return false, fmt.Errorf("isPromotionGameWalletExist.financeClient.ListUserWallet error! err(%+v) resp(%+v) userId:%d", err, wallets, userId)
	}

	if wallets.WalletList != nil {
		return true, nil
	}

	return false, nil
}

func getSingleManualJoinPromotionStatus(l Logic, record *model.UserJoinRecord, userId int64) (status promotion.PromotionStatus, canQuit bool, err error) {
	var walletExist bool
	if record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame {
		walletExist, err = isPromotionGameWalletExist(l, userId)
		if err != nil {
			l.Errorf("getSingleManualJoinPromotionStatus.getWalletExist failed: %+v, userId: %d, promotionId: %v", err, userId, record.PromotionId)
			return
		}
	}

	promotionIdToCountMap, err := getTransactionCount(l, []int64{record.PromotionId}, userId)
	if err != nil {
		return 0, false, err
	}

	status, canQuit = getManualJoinPromotionStatus(record, walletExist, promotionIdToCountMap)
	return
}

func getManualJoinPromotionStatus(record *model.UserJoinRecord, walletExist bool, promotionIdToTransactionCountMap map[int64]int64) (status promotion.PromotionStatus, canQuit bool) {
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

func getFirstDepositPromotionStatus(l Logic, prom *model.Promotion, userId int64, promotionIdToCountMap map[int64]int64) (status promotion.PromotionStatus, err error) {
	firstDepositPromotion, err := l.GetSvcCtx().Dao.FirstDepositPromotionDao().GetByPromotionId(l.GetCtx(), prom.Id)
	if err != nil {
		l.Errorf("getFirstDepositPromotionStatus.FirstDepositPromotionDao GetByPromotionId err(%+v), promotionId: %d, userId: %d", err, prom.Id, userId)
		return promotion.PromotionStatus_PromotionStatusUnknown, MySqlError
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
