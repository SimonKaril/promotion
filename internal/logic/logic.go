package logic

import (
	"fmt"
	"reflect"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/promotion/internal/logic/promotionStatus"

	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/pkg/errors"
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

	if prom.GetMode() == promotion.PromotionMode_PromotionModeCash {
		return nil
	}

	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与
	abstractConditions := convertConditionsToAbstract(conditions)
	for _, condition := range abstractConditions {
		if condition.GetPromotionRequireAmountFlowMultiplier() <= 0 {
			return fmt.Errorf("promotion's condition requireAmountFlowMultiplier must be greater than 0. prom: %v, conditions:%v", prom, condition)
		}
	}
	//注册送可以为默认的游戏活动并且不需要检查活动类型数组
	if key == promotion.PromotionType_PromotionTypeRegister {
		return nil
	}

	if prom.GetJoin() == promotion.PromotionJoinType_PromotionJoinTypeDefault {
		return fmt.Errorf("game promotion must be manual join. prom: %v", prom)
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

	return nil
}

var (
	MySqlError = errors.New("mysql error")
	RpcError   = errors.New("rpc error")
)

func getPromotionsStatus(l Logic, promotions []model.Promotion, userId int64) ([]*promotion.UserPromotionStat, error) {
	items := make([]*promotion.UserPromotionStat, 0, len(promotions))

	// Get joined promotions and game wallet status
	joinedPromotions, joinedIdToRecord, err := getJoinedPromotions(l, userId)
	if err != nil {
		return items, err
	}

	gameWalletExist, err := isPromotionGameWalletExist(l, userId)
	if err != nil {
		l.Errorf("isPromotionGameWalletExist failed: %+v, userId: %d", err, userId)
		return items, RpcError
	}

	// Get transaction counts
	promotionIds := make([]int64, 0, len(joinedPromotions))
	for _, v := range joinedPromotions {
		promotionIds = append(promotionIds, v.PromotionId)
	}

	transactionCountsMap, err := getTransactionCount(l, promotionIds, userId)
	if err != nil {
		return nil, MySqlError
	}

	hasProcessingGamePromotion := hasActiveGamePromotion(joinedPromotions)
	l.Infof("getPromotionsStatus joinedPromotions:%v, hasProcessingGamePromotion:%v, transactionCountsMap:%v",
		joinedPromotions, hasProcessingGamePromotion, transactionCountsMap)

	// Process each promotion
	for _, v := range promotions {
		v := v
		stat := &promotion.UserPromotionStat{PromotionId: v.Id}

		if v.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
			var message promotionStatus.PromotionMessage
			stat.Status, message, err = getDefaultJoinPromotionStatus(l, &v, userId, transactionCountsMap)
			stat.Message = createMessageMap(message)
		} else {
			ctx := &PromotionStatusContext{
				Mode:                       v.Mode,
				GameWalletExist:            gameWalletExist,
				HasProcessingGamePromotion: hasProcessingGamePromotion,
				DefaultStatus:              promotion.PromotionStatus_PromotionStatusCanJoin,
				Logic:                      l,
				UserId:                     userId,
				PromotionType:              promotion.PromotionType(v.Key),
				Message:                    promotionStatus.DepositStatusVerificationFailed,
			}

			if record, ok := joinedIdToRecord[v.Id]; ok {
				var message promotionStatus.PromotionMessage
				stat.Status, stat.CanQuit, message = getManualJoinPromotionStatus(record, gameWalletExist, transactionCountsMap, hasProcessingGamePromotion)
				stat.Message = createMessageMap(message)
			} else {
				status, err := determineUnjoinedPromotionStatus(ctx)
				if err != nil {
					return items, err
				}
				stat.Status = status
				stat.Message = createMessageMap(ctx.Message)
			}
		}

		if err != nil {
			return items, err
		}
		items = append(items, stat)
	}
	return items, nil
}

func getJoinedPromotions(l Logic, userId int64) ([]model.UserJoinRecord, map[int64]*model.UserJoinRecord, error) {
	joinedPromotions, err := l.GetSvcCtx().Dao.UserJoinRecordDao().List(l.GetCtx(), userId,
		db.PromotionFilterScope(db.EventTimeScope(time.Now().UnixMilli()), db.DisabledScope(false)))
	if err != nil {
		l.Errorf("GetUserPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return nil, nil, MySqlError
	}

	joinedIdToRecord := make(map[int64]*model.UserJoinRecord)
	for _, v := range joinedPromotions {
		v := v
		joinedIdToRecord[v.PromotionId] = &v
	}

	return joinedPromotions, joinedIdToRecord, nil
}

func hasActiveGamePromotion(records []model.UserJoinRecord) bool {
	for _, record := range records {
		if record.QuitTime == 0 && record.CompleteTime == 0 &&
			record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame {
			return true
		}
	}
	return false
}

type PromotionStatusContext struct {
	Mode                       promotion.PromotionMode
	GameWalletExist            bool
	HasProcessingGamePromotion bool
	DefaultStatus              promotion.PromotionStatus
	Logic                      Logic
	UserId                     int64
	PromotionType              promotion.PromotionType
	Message                    promotionStatus.PromotionMessage
}

type PromotionStatusRule func(ctx *PromotionStatusContext) (promotion.PromotionStatus, bool)

func EvaluatePromotionStatus(ctx *PromotionStatusContext, rules []PromotionStatusRule) (promotion.PromotionStatus, bool) {
	for _, rule := range rules {
		status, canQuit := rule(ctx)
		if status != promotion.PromotionStatus_PromotionStatusUnknown {
			return status, canQuit
		}
	}

	return ctx.DefaultStatus, false
}

func UnjoinedPromotionStatusRule(ctx *PromotionStatusContext) (promotion.PromotionStatus, bool) {
	// Check first deposit status only for FirstDeposit promotions
	if ctx.PromotionType == promotion.PromotionType_PromotionTypeFirstDeposit {
		firstDepositResp, err := cashFlow.NewCashFlowClient(ctx.Logic.GetSvcCtx().CashFlowCli.Conn()).GetFirstDepositOrder(
			ctx.Logic.GetCtx(),
			&cashFlow.GetFirstDepositOrderRequest{UserId: ctx.UserId},
		)
		if err != nil {
			ctx.Logic.Errorf("GetFirstDepositOrder failed: %+v, userId: %d", err, ctx.UserId)
			ctx.Message = promotionStatus.DepositStatusVerificationFailed
			return promotion.PromotionStatus_PromotionStatusForbiddenJoin, false
		}

		if firstDepositResp.BaseResp.Code != svcErr.Success {
			ctx.Message = promotionStatus.DepositStatusVerificationFailed
			return promotion.PromotionStatus_PromotionStatusForbiddenJoin, true
		}

		if firstDepositResp.DepositOrder != nil {
			ctx.Message = promotionStatus.AlreadyDeposited
			return promotion.PromotionStatus_PromotionStatusForbiddenJoin, true
		}
	}

	// Original game promotion check
	if ctx.Mode == promotion.PromotionMode_PromotionModeGame {
		if ctx.GameWalletExist {
			ctx.Message = promotionStatus.ActiveGameWallet
			return promotion.PromotionStatus_PromotionStatusForbiddenJoin, true
		}
		if ctx.HasProcessingGamePromotion {
			ctx.Message = promotionStatus.OngoingGamePromotion
			return promotion.PromotionStatus_PromotionStatusForbiddenJoin, true
		}
	}

	return promotion.PromotionStatus_PromotionStatusCanJoin, false
}

func determineUnjoinedPromotionStatus(ctx *PromotionStatusContext) (promotion.PromotionStatus, error) {
	rules := []PromotionStatusRule{
		UnjoinedPromotionStatusRule,
	}

	status, _ := EvaluatePromotionStatus(ctx, rules)
	return status, nil
}

func getTransactionCount(l Logic, promotionIds []int64, userId int64) (promotionIdToCountMap map[int64]int64, err error) {
	var transactionCounts []model.PromotionTransactionCountExt
	transactionCounts, err = l.GetSvcCtx().Dao.PromotionTransactionDao().Counts(l.GetCtx(),
		db.UserIdScope(userId),
		db.PromotionIdsInScope(promotionIds),
		db.Groups("promotion_id"),
		db.Selects("COUNT(*) as count", "promotion_id"),
	)
	if err != nil {
		l.Errorf("getTransactionCount failed: %+v, userId: %d, promotionIds: %v", err, userId, promotionIds)
		return
	}

	promotionIdToCountMap = make(map[int64]int64)
	for _, tCount := range transactionCounts {
		promotionIdToCountMap[tCount.PromotionId] = tCount.Count
	}

	return
}

func getDefaultJoinPromotionStatus(l Logic, prom *model.Promotion, userId int64, promotionIdToCountMap map[int64]int64) (status promotion.PromotionStatus, message promotionStatus.PromotionMessage, err error) {
	switch prom.Key {
	case int32(promotion.PromotionType_PromotionTypeRegister):
		status = promotion.PromotionStatus_PromotionStatusCompleted
		message = promotionStatus.RegisterPromotionCompleted

	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		firstDepositPromotionStatus, errs := getFirstDepositPromotionStatus(l, prom, userId, promotionIdToCountMap)
		if errs != nil {
			return 0, message, errs
		}
		status = firstDepositPromotionStatus
		if status == promotion.PromotionStatus_PromotionStatusCompleted {
			message = promotionStatus.FirstDepositPromotionCompleted
		} else {
			message = promotionStatus.DepositPromotionProcessing
		}

	case int32(promotion.PromotionType_PromotionTypeInvite),
		int32(promotion.PromotionType_PromotionTypeDeposit):
		status = promotion.PromotionStatus_PromotionStatusProcessing
		message = promotionStatus.PromotionProcessing
	}

	return
}

func isPromotionGameWalletExist(l Logic, userId int64) (bool, error) {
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

	//获取用户参加（参加过和退出的）的有效的活动
	joinedPromotions, err := l.GetSvcCtx().Dao.UserJoinRecordDao().List(l.GetCtx(), userId, db.PromotionFilterScope(db.EventTimeScope(time.Now().UnixMilli()), db.DisabledScope(false)))
	if err != nil {
		l.Errorf("getSingleManualJoinPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return 0, false, err
	}

	hasProcessingGamePromotion := false
	for _, record := range joinedPromotions {
		// 进行中的活动
		if record.QuitTime == 0 && record.CompleteTime == 0 && record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame {
			hasProcessingGamePromotion = true
		}
	}

	status, canQuit, _ = getManualJoinPromotionStatus(record, walletExist, promotionIdToCountMap, hasProcessingGamePromotion)
	return
}

func getManualJoinPromotionStatus(record *model.UserJoinRecord, walletExist bool, promotionIdToTransactionCountMap map[int64]int64, hasProcessingGamePromotion bool) (status promotion.PromotionStatus, canQuit bool, message promotionStatus.PromotionMessage) {
	canQuit = false
	if record.Promotion.Key == int32(promotion.PromotionType_PromotionTypeRegister) {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		message = promotionStatus.RegisterPromotionCompleted
		return
	}
	if record.CompleteTime > 0 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
		message = promotionStatus.PromotionCompleted
		return
	}

	if record.QuitTime > 0 {
		if promotionIdToTransactionCountMap[record.PromotionId] > 0 {
			status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			message = promotionStatus.CannotQuitWithTransaction
			return
		}

		switch record.Promotion.Mode {
		case promotion.PromotionMode_PromotionModeGame:
			if walletExist || hasProcessingGamePromotion {
				status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
				message = promotionStatus.OngoingGamePromotion
			} else {
				status = promotion.PromotionStatus_PromotionStatusCanJoin
			}
		case promotion.PromotionMode_PromotionModeCash:
			status = promotion.PromotionStatus_PromotionStatusCanJoin
		}
		message = promotionStatus.PromotionQuitted
		return
	}

	status = promotion.PromotionStatus_PromotionStatusProcessing
	message = promotionStatus.PromotionProcessing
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

	count := len(firstDepositPromotion.FirstDepositPromotionConditionList[0].CurrencyAmountInfoList)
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

func createMessageMap(msg promotionStatus.PromotionMessage) map[string]string {
	return map[string]string{
		"en-US": msg.EN,
		"vi-VN": msg.VN,
		"zh-CN": msg.CN,
	}
}
