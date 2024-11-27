package logic

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/promotion/dao/db"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/mr"
	"math/rand"
	"sync"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/finance"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/base"
	"github.com/zeromicro/go-zero/core/logx"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/types/promotion"
)

func packageBaseResponse(code int32, msg string) *promotion.BaseResponse {
	return &promotion.BaseResponse{
		Code:    code,
		Message: msg,
	}
}

func successResp() *promotion.BaseResponse {
	return &promotion.BaseResponse{
		Code:    svcErr.Success,
		Message: svcErr.SuccessTxt,
	}
}

func paginationCheck(in *promotion.Pagination) *promotion.Pagination {
	if in == nil {
		return &promotion.Pagination{
			Page:     1,
			PageSize: 10,
		}
	}

	if in.Page <= 0 {
		in.Page = 1
	}
	if in.PageSize <= 0 {
		in.PageSize = 10
	} else if in.PageSize > 100 {
		in.PageSize = 100
	}
	return in
}

func pageTo(pg *promotion.Pagination) (offset, limit int) {
	limit = int(pg.PageSize)
	offset = limit * int(pg.Page-1)
	return
}

func paginate[T any](slice []T, page, size int) []T {
	start := (page - 1) * size
	if start >= len(slice) {
		return []T{} // 超出范围，返回空切片
	}

	end := start + size
	if end > len(slice) {
		end = len(slice) // 防止超出 slice 长度
	}

	return slice[start:end]
}

func GetStartAndEndOfTodayByTimezone(timezone string) (int64, int64) {
	//now := time.Now().UTC()
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
	return start, end
}

func UniqueStringSlice(s []string) []string {
	seen := make(map[string]bool)

	var result []string
	for _, c := range s {
		if !seen[c] {
			seen[c] = true
			result = append(result, c)
		}
	}
	return result
}

func GetValidatedUpdateEventStart(ctx context.Context, start, end int64, promo *model.Promotion) (int64, *promotion.BaseResponse) {
	now := time.Now()

	// 过期活动不可修改
	if time.UnixMilli(promo.EventEnd).Before(now) {
		logx.Infof("expired promotion. invite promotion(%d) update(%+v)", promo.Id, promo)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	// 更新活动结束时间不能早于当前时间
	if time.UnixMilli(end).Before(now) {
		logx.WithContext(ctx).Infof("promotion end time to a time before current time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	// 修改了活动开始时间
	if start != promo.EventStart {
		// 活动开始以后,禁止更新活动开始时间
		if time.UnixMilli(promo.EventStart).Before(now) {
			logx.WithContext(ctx).Infof("started promotion event start time not updatable. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
			return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			//活动未开始,开始时间不可早于当前时间（容许一分钟）
			if time.UnixMilli(start).Before(now.Add(-time.Minute)) {
				logx.WithContext(ctx).Infof("promotion event start time cannot be earlier than now. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
				return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			} else if time.UnixMilli(start).Before(now.Add(time.Minute)) {
				// 容忍时间误差内替换为服务当前时间
				start = now.UnixMilli()
			}
		}
	}
	if start > end {
		logx.WithContext(ctx).Infof("promotion event end time cannot be earlier than start time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	return start, nil
}

func getUserInfoFromUserId(l Logic, userId int64) (*users.User, error) {
	rpcUser, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).GetUserInfoByUserId(l.GetCtx(), &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || rpcUser.BaseResp.Code != svcErr.Success {
		return nil, fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUser)
	}

	return rpcUser.User, err
}

func getUsersFromUserIds(l Logic, userIdsSet map[int64]struct{}) ([]*users.User, error) {
	userIds := make([]int64, 0)
	for id := range userIdsSet {
		userIds = append(userIds, id)
	}

	rpcUsers, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).ListUser(l.GetCtx(), &users.ListUserRequest{UserId: userIds})
	if err != nil || rpcUsers.BaseResp.Code != svcErr.Success {
		return make([]*users.User, 0), fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUsers)
	}

	return rpcUsers.UserList, err
}

func makeUsersInfo(l Logic, userIds []int64) ([]*users.User, error) {
	userInfos := make([]*users.User, 0, len(userIds))
	for _, userId := range userIds {
		u := &users.User{
			Id:           userId,
			NickName:     getRandomValue(userId, "name"),
			Account:      getRandomValue(userId, "account"),
			OpenCurrency: []string{"USD", "RMY"},
			AgentId:      rand.Int63()%100 + 100,
		}
		userInfos = append(userInfos, u)
	}

	return userInfos, nil
}

func getUserBetSum(l Logic, userId int64, currency string) (string, error) {
	amount, err := l.GetSvcCtx().Cache.ReportCache().GetUserBetTopUpAmount(l.GetCtx(), userId, currency, CashTypeBet)
	if err == nil && amount != "" {
		return amount, nil
	}
	if err != nil {
		logx.Errorf("getUserBetSum redis.GetUserBetTopUpAmount error! err: (%+v)", err)
	}

	financeClient := finance.NewFinanceClient(l.GetSvcCtx().FinanceCli.Conn())
	req := &finance.SumGameBetForUserRequest{
		UserId:       userId,
		CurrencyCode: currency,
	}

	betResp, err := financeClient.SumGameBetForUser(l.GetCtx(), req)
	if err != nil || betResp.BaseResp.Code != svcErr.Success {
		return "", fmt.Errorf("cashFlowClient.SumAmountForUserDeposit error! err(%+v) resp(%+v)", err, betResp)
	}
	if betResp.Sum == "" {
		betResp.Sum = "0"
	}

	err = l.GetSvcCtx().Cache.ReportCache().SetUserBetTopUpAmount(l.GetCtx(), userId, betResp.Sum, currency, CashTypeBet)
	if err != nil {
		logx.Errorf("getUserBetSum redis.SetUserBetTopUpAmount error! err: (%+v)", err)
	}

	return betResp.Sum, nil
}

func getUserTopUpSum(l Logic, userId int64, currency string) (string, error) {
	amount, err := l.GetSvcCtx().Cache.ReportCache().GetUserBetTopUpAmount(l.GetCtx(), userId, currency, CashTypeTopUp)
	if err == nil && amount != "" {
		return amount, nil
	}
	if err != nil {
		logx.Errorf("getUserBetSum redis.GetUserBetTopUpAmount error! err: (%+v)", err)
	}
	cashFlowClient := cashFlow.NewCashFlowClient(l.GetSvcCtx().CashFlowCli.Conn())
	req := &cashFlow.SumAmountForUserDepositRequest{
		UserId:   userId,
		Currency: currency,
	}
	depositResp, err := cashFlowClient.SumAmountForUserDeposit(l.GetCtx(), req)
	if err != nil || depositResp.BaseResp.Code != svcErr.Success {
		return "", fmt.Errorf("cashFlowClient.SumAmountForUserDeposit error! err(%+v) resp(%+v)", err, depositResp)
	}
	if depositResp.Sum == "" {
		depositResp.Sum = "0"
	}

	err = l.GetSvcCtx().Cache.ReportCache().SetUserBetTopUpAmount(l.GetCtx(), userId, depositResp.Sum, currency, CashTypeTopUp)
	if err != nil {
		logx.Errorf("getUserBetSum redis.SetUserBetTopUpAmount error! err: (%+v)", err)
	}

	return depositResp.Sum, nil
}

func storeCashItem(cashCategory, currency, betSum string, uid int64, m map[int64]map[string]CashItem) error {
	betNum, err := decimal.NewFromString(betSum)
	if err != nil {
		logx.Errorf("storeCashItem NewFromString:%s, err:%v", betSum, err)
		return err
	}
	item := CashItem{
		Currency: currency,
		Amount:   betNum.IntPart(),
	}
	detailMu.Lock()
	defer detailMu.Unlock()
	if _, ok := m[uid]; !ok {
		m[uid] = make(map[string]CashItem)
	}
	m[uid][currency+cashCategory] = item

	return nil
}

func getRandomValue(uid int64, typ string) string {
	return fmt.Sprintf("%d-%d-%s", uid, rand.Int()%100, typ)
}

func fetchModelDiff(original, updated interface{}) ([]byte, []byte, error) {
	o, u, err := utils.CalculateMapDifferences(original, updated, utils.DifferenceConfig{
		FieldNamesMapping:  base.NaturalKey,
		FieldValuesMapping: base.NaturalValue,
	})
	if err != nil {
		return nil, nil, err
	}
	return o, u, nil
}

func emptyResponseForInvitePromotionReportDetailListRequest(in *promotion.GetInvitePromotionReportDetailListRequest, res *promotion.InvitePromotionReportDetailResponse) (*promotion.InvitePromotionReportDetailResponse, error) {
	in.Pagination.Total = 0
	res.Items = make([]*promotion.InvitePromotionReportDetail, 0)
	res.TotalBetItems = make([]*promotion.CashItem, 0)
	res.TotalTopUpItems = make([]*promotion.CashItem, 0)
	res.Pagination = in.Pagination
	res.BaseResp = successResp()

	return res, nil
}

func UniqueSet[T comparable](list []T) map[T]struct{} {
	set := make(map[T]struct{})

	for _, elem := range list {
		if _, exists := set[elem]; !exists {
			set[elem] = struct{}{}
		}
	}
	return set
}

func IntersectionList[T comparable](listA, listB *[]T) []T {
	set := make(map[T]struct{})
	for _, item := range *listA {
		set[item] = struct{}{}
	}

	var result []T
	for _, item := range *listB {
		if _, exists := set[item]; exists {
			result = append(result, item)
		}
	}
	return result
}

func UnionList[T comparable](lists ...*[]T) []T {
	set := make(map[T]struct{})
	result := make([]T, 0, len(*lists[0]))

	for _, list := range lists {
		for _, elem := range *list {
			if _, exists := set[elem]; !exists {
				set[elem] = struct{}{}
				result = append(result, elem)
			}
		}
	}

	return result
}

func checkPromotionIsLegal(prom PromotionRequireFlowMultiplier, promM PromotionMode) bool {
	// 当活动为游戏活动时，流水不能为0并且参与方式必须为主动参与
	if (promM.GetJoinType() == promotion.PromotionJoinType_PromotionJoinTypeManual || prom.GetPromotionRequireAmountFlowMultiplier() <= 0) && promM.GetMode() == promotion.PromotionMode_PromotionModeGame {
		return false
	}

	return true
}

func checkPromotionsStatus(l Logic, promotionIds []int64, userId int64) ([]*promotion.UserPromotionStat, error) {
	items := make([]*promotion.UserPromotionStat, len(promotionIds))
	//获取要查询的活动
	promotions, _, err := l.GetSvcCtx().Dao.PromotionDao().List(l.GetCtx(), db.IdsScope(promotionIds), db.DisabledScope(false))
	if err != nil {
		l.Errorf("GetUserPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return items, err
	}
	//获取用户已参加的有效的活动
	joinedPromotions, err := l.GetSvcCtx().Dao.UserJoinRecordDao().Records(l.GetCtx(), userId, db.PromotionFilterScope(db.EventTimeScope(time.Now().UnixMilli()), db.DisabledScope(false)))
	if err != nil {
		l.Errorf("GetUserPromotionStatus PromotionDao List failed: %+v, userId: %d", err, userId)
		return items, err
	}
	joinedIds := make(map[int64]struct{})
	for _, v := range joinedPromotions {
		joinedIds[v.PromotionId] = struct{}{}
	}

	for _, v := range promotions {
		v := v
		_, ok := joinedIds[v.Id]
		stat := &promotion.UserPromotionStat{PromotionId: v.Id, PromotionTitle: v.Title}
		if ok || v.JoinType == int32(promotion.PromotionJoinType_PromotionJoinTypeDefault) { //用户已参与的活动 或者是被动参与的活动都需要判断状态
			// 注册送和邀请送都强制默认参与，只有充值送、首充送和转盘送可以主动参与和退出，在没有享受优惠的情况下可以主动退出（也可以直接通过主动参与退出这些活动）
			status, err := checkJoinedPromotionStatus(l, &v, userId)
			if err != nil {
				l.Errorf("GetUserPromotionStatus checkJoinedPromotionStatus failed: %+v", err)
				return items, err
			}
			stat.Status = status
		} else { //没参与的 需要主动参与的活动都返回未参与
			stat.Status = promotion.PromotionStatus_PromotionStatusUnJoin
		}

		items = append(items, stat)
	}

	return items, nil
}

func checkJoinedPromotionStatus(l Logic, prom *model.Promotion, userId int64) (promotion.PromotionStatus, error) {
	//检查是否已完成
	switch prom.Key {
	case int32(promotion.PromotionType_PromotionTypeRegister):
		return promotion.PromotionStatus_PromotionStatusCompleted, nil
	case int32(promotion.PromotionType_PromotionTypeFirstDeposit):
		//检查 是否有每笔订单
		firstDepositPromotionStatus, err := checkFirstDepositPromotionStatus(l, prom.Id, userId)
		if err != nil {
			return promotion.PromotionStatus_PromotionStatusUnknown, err
		}
		return firstDepositPromotionStatus, nil
	case int32(promotion.PromotionType_PromotionTypeInvite), int32(promotion.PromotionType_PromotionTypeDeposit):
		//如果有任意一笔当前活动的优惠金记录，则已领取了奖励
		transaction, err := l.GetSvcCtx().Dao.PromotionTransactionDao().GetByModel(l.GetCtx(), model.PromotionTransaction{PromotionId: prom.Id, UserId: userId})
		if err != nil {
			l.Errorf("PromotionTransactionDao GetByModel err(%+v), promotionId: %d, userId: %d key: %d", err, prom.Id, userId, prom.Key)
			return promotion.PromotionStatus_PromotionStatusUnknown, err
		}

		if transaction != nil {
			return promotion.PromotionStatus_PromotionStatusProcessingOwnAward, nil
		}

		return promotion.PromotionStatus_PromotionStatusProcessingNoAward, nil
	}

	return promotion.PromotionStatus_PromotionStatusCompleted, nil
}

var firstDepositMu sync.Mutex

func checkFirstDepositPromotionStatus(l Logic, promotionId, userId int64) (promotion.PromotionStatus, error) {
	firstDepositPromotion, err := l.GetSvcCtx().Dao.FirstDepositPromotionDao().GetByPromotionId(l.GetCtx(), promotionId)
	if err != nil {
		l.Errorf("FirstDepositPromotionDao GetByPromotionId err(%+v), promotionId: %d", err, promotionId)
		return promotion.PromotionStatus_PromotionStatusUnknown, err
	}
	for _, cond := range firstDepositPromotion.FirstDepositPromotionConditionList {
		funcs := make([]func() error, 0)
		count := 0
		for _, currencyCond := range cond.CurrencyAmountInfoList {
			//获取每种货币的充值订单
			currency := currencyCond.Currency
			funcs = append(funcs, func() error {
				orderResp, err := cashFlow.NewCashFlowClient(l.GetSvcCtx().CashFlowCli.Conn()).GetFirstDepositOrder(l.GetCtx(), &cashFlow.GetFirstDepositOrderRequest{
					UserId:   userId,
					Currency: currency,
				})
				if err != nil {
					l.Errorf("GetFirstDepositOrder err(%+v)", err)
					return err
				}
				//用户没有首充记录也不报错，还需要继续统计其他货币
				if orderResp.BaseResp.Code != svcErr.Success && orderResp.BaseResp.Code != svcErr.SvcErrorNoRecord {
					l.Errorf("GetFirstDepositOrder err(%+v)", orderResp.BaseResp)
					return nil
				}

				if orderResp.DepositOrder != nil {
					firstDepositMu.Lock()
					defer firstDepositMu.Unlock()
					count++
				}

				return nil
			})
		}

		err := mr.Finish(funcs...)
		if err != nil {
			return promotion.PromotionStatus_PromotionStatusUnknown, err
		}
		//两种情况，判断活动是不是仍在进行中，1. 每笔订单 2.首笔订单
		if (cond.RequireEveryCurrency && count != len(cond.CurrencyAmountInfoList)) || (!cond.RequireEveryCurrency && count != 0) {
			return promotion.PromotionStatus_PromotionStatusProcessingNoAward, err
		}
	}

	return promotion.PromotionStatus_PromotionStatusCompleted, err
}
