package promotionStatus

import (
	"fmt"
	"git.168tzi.com/cash/common/protocol/users"
	"time"

	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/types/promotion"
)

type Context struct {
	JoinRecord                 *model.UserJoinRecord
	GameWalletExist            bool
	HasProcessingGamePromotion bool
	DefaultStatus              promotion.PromotionStatus
	Logic                      types.Logic
	UserId                     int64
	TransactionCount           int64
	UserCreateTime             int64
	Prom                       *model.Promotion
	HasFirstDepositOrder       bool
}

func GetUserPromotionStatuses(l types.Logic, promotions []model.Promotion, userId int64, in *promotion.GetUserPromotionStatusRequest) ([]*promotion.UserPromotionStat, error) {
	items := make([]*promotion.UserPromotionStat, 0, len(promotions))
	userRes, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).GetUserInfoByUserId(l.GetCtx(), &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil {
		return items, err
	}
	if userRes.BaseResp.Code != svcErr.Success {
		return items, RpcError
	}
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
	l.Infof("GetPromotionsStatus joinedPromotions:%v, hasProcessingGamePromotion:%v, transactionCountsMap:%v",
		joinedPromotions, hasProcessingGamePromotion, transactionCountsMap)

	// Process each promotion
	for _, v := range promotions {
		v := v
		stat := &promotion.UserPromotionStat{PromotionId: v.Id}
		if v.Disabled || v.EventStart > time.Now().UnixMilli() || v.EventEnd < time.Now().UnixMilli() {
			stat.Status = promotion.PromotionStatus_PromotionStatusForbiddenJoin
			items = append(items, stat)
			continue
		}
		ctx := &Context{
			GameWalletExist:            in.GameWalletExist,
			HasProcessingGamePromotion: hasProcessingGamePromotion,
			DefaultStatus:              promotion.PromotionStatus_PromotionStatusForbiddenJoin,
			Logic:                      l,
			UserId:                     userId,
			TransactionCount:           transactionCountsMap[v.Id],
			UserCreateTime:             in.UserCreateTime,
			Prom:                       &v,
			HasFirstDepositOrder:       in.HasFirstDepositOrder,
		}

		if v.Join == promotion.PromotionJoinType_PromotionJoinTypeDefault {
			stat.Status, _ = determineDefaultJoinPromotionStatus(ctx)
		} else { //注册送和邀请好友都是默认参与
			if record, ok := joinedIdToRecord[v.Id]; ok {
				ctx.JoinRecord = record
				stat.Status, stat.CanQuit = determineManuelJoinPromotionStatus(ctx)
			} else {
				status, _ := determineUnJoinedPromotionStatus(ctx)
				stat.Status = status
			}
		}

		items = append(items, stat)
	}
	return items, nil
}

func determineDefaultJoinPromotionStatus(ctx *Context) (promotion.PromotionStatus, bool) {
	rules := []Rule{
		defaultJoinPromotionStatusRule,
	}

	return evaluateStatusWithRules(ctx, rules)
}

func determineManuelJoinPromotionStatus(ctx *Context) (promotion.PromotionStatus, bool) {
	rules := []Rule{
		manualJoinPromotionStatusRule,
	}

	return evaluateStatusWithRules(ctx, rules)
}

func determineUnJoinedPromotionStatus(ctx *Context) (promotion.PromotionStatus, bool) {
	rules := []Rule{
		unJoinedPromotionStatusRule,
	}

	return evaluateStatusWithRules(ctx, rules)
}

func getJoinedPromotions(l types.Logic, userId int64) ([]model.UserJoinRecord, map[int64]*model.UserJoinRecord, error) {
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

func getTransactionCount(l types.Logic, promotionIds []int64, userId int64) (promotionIdToCountMap map[int64]int64, err error) {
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

func isPromotionGameWalletExist(l types.Logic, userId int64) (bool, error) {
	wallets, err := finance.NewFinanceClient(l.GetSvcCtx().FinanceCli.Conn()).ListUserWallet(l.GetCtx(), &finance.ListUserWalletRequest{UserId: userId, Type: 3})
	if err != nil || wallets.BaseResp.Code != svcErr.Success {
		return false, fmt.Errorf("isPromotionGameWalletExist.financeClient.ListUserWallet error! err(%+v) resp(%+v) userId:%d", err, wallets, userId)
	}

	if wallets.WalletList != nil {
		return true, nil
	}

	return false, nil
}

func GetSingleManualJoinPromotionStatus(l types.Logic, record *model.UserJoinRecord, userId int64) (status promotion.PromotionStatus, canQuit bool, err error) {
	ctx := &Context{
		Logic:      l,
		JoinRecord: record,
		UserId:     userId,
	}

	if record.Promotion.Mode == promotion.PromotionMode_PromotionModeGame {
		ctx.GameWalletExist, err = isPromotionGameWalletExist(l, userId)
		if err != nil {
			l.Errorf("GetSingleManualJoinPromotionStatus.getWalletExist failed: %+v, userId: %d, promotionId: %v", err, userId, record.PromotionId)
			return
		}
	}

	countMap, err := getTransactionCount(l, []int64{record.PromotionId}, userId)
	if err != nil {
		return 0, false, err
	}
	ctx.TransactionCount = countMap[record.PromotionId]

	ctx.HasProcessingGamePromotion = false

	status, canQuit = determineManuelJoinPromotionStatus(ctx)
	return
}

func getFirstDepositPromotionStatus(l types.Logic, promotionId, userId int64, transactionCount int64) (status promotion.PromotionStatus, err error) {
	firstDepositPromotion, err := l.GetSvcCtx().Dao.FirstDepositPromotionDao().GetByPromotionId(l.GetCtx(), promotionId)
	if err != nil {
		l.Errorf("getFirstDepositPromotionStatus.FirstDepositPromotionDao GetByPromotionId err(%+v), promotionId: %d, userId: %d", err, promotionId, userId)
		return promotion.PromotionStatus_PromotionStatusUnknown, MySqlError
	}

	count := len(firstDepositPromotion.FirstDepositPromotionConditionList[0].CurrencyAmountInfoList)
	status = promotion.PromotionStatus_PromotionStatusProcessing
	if firstDepositPromotion.Promotion.RequireEveryCurrency {
		if transactionCount == int64(count) {
			status = promotion.PromotionStatus_PromotionStatusCompleted
		}
		return
	}

	if transactionCount >= 1 {
		status = promotion.PromotionStatus_PromotionStatusCompleted
	}
	return
}

func createMessageMap(msg PromotionMessage) map[string]string {
	return map[string]string{
		"en-US": msg.EN,
		"vi-VN": msg.VN,
		"zh-CN": msg.CN,
	}
}
