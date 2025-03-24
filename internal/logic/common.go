package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/promotion/dao/db"
	"github.com/shopspring/decimal"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/base"
	"github.com/zeromicro/go-zero/core/logx"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/internal/types"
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

func GetStartAndEndOfDaysByTimezone(timezone string, day int32, prom *model.Promotion) (start, end int64) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	if day == 1 {
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
		end = time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
		return
	}

	eventStartTime := time.UnixMilli(prom.EventStart).In(loc)
	eventStartMidnight := utils.TruncateToDayByTimezone(eventStartTime)
	todayMidnight := utils.TruncateToDayByTimezone(now)

	daysGap := int32(todayMidnight.Sub(eventStartMidnight).Hours() / 24)
	// 进行地板除，计算出当前时间，处于第N个优惠周期内
	n := daysGap / day
	start = eventStartTime.UnixMilli()
	end = eventStartMidnight.Add(time.Hour * 24 * time.Duration(day)).UnixMilli()
	if n > 0 {
		start = eventStartMidnight.Add(time.Hour * 24 * time.Duration(n*day)).UnixMilli()
		end = eventStartMidnight.Add(time.Hour * 24 * time.Duration((n+1)*day)).UnixMilli()
	}

	return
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

func getUserInfoFromUserId(l types.Logic, userId int64) (*users.User, error) {
	rpcUser, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).GetUserInfoByUserId(l.GetCtx(), &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || rpcUser.BaseResp.Code != svcErr.Success {
		return nil, fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUser)
	}

	return rpcUser.User, err
}

func getUsersFromUserIds(l types.Logic, userIdsSet map[int64]struct{}) ([]*users.User, error) {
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

func makeUsersInfo(l types.Logic, userIds []int64) ([]*users.User, error) {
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

func getUserBetSum(l types.Logic, userId int64, currency string) (string, error) {
	amount, err := l.GetSvcCtx().Cache.ReportCache().GetUserBetTopUpAmount(l.GetCtx(), userId, currency, CashTypeBet)
	if err == nil && amount != "" {
		return amount, nil
	}
	if err != nil {
		l.Errorf("getUserBetSum redis.GetUserBetTopUpAmount error! err: (%+v)", err)
	}

	gameCli := games.NewGamesClient(l.GetSvcCtx().GamesCli.Conn())
	req := &games.SumValidBetAmountRequest{
		UserList: []*games.BetUserList{{UserId: userId, Currency: currency}},
	}
	betResp, err := gameCli.SumValidBetAmount(l.GetCtx(), req)
	if err != nil || betResp.BaseResp.Code != svcErr.Success {
		return "", fmt.Errorf("cashFlowClient.SumValidBetAmount error! err(%+v) resp(%+v)", err, betResp)
	}
	sum := ""
	if len(betResp.List) == 0 || betResp.List[0].Amount == "" {
		sum = "0"
	} else {
		sum = betResp.List[0].Amount
	}

	err = l.GetSvcCtx().Cache.ReportCache().SetUserBetTopUpAmount(l.GetCtx(), userId, sum, currency, CashTypeBet)
	if err != nil {
		l.Errorf("getUserBetSum redis.SetUserBetAmount error! err: (%+v)", err)
	}

	return sum, nil
}

func getUserTopUpSum(l types.Logic, userId int64, currency string) (string, error) {
	amount, err := l.GetSvcCtx().Cache.ReportCache().GetUserBetTopUpAmount(l.GetCtx(), userId, currency, CashTypeTopUp)
	if err == nil && amount != "" {
		return amount, nil
	}
	if err != nil {
		l.Errorf("getUserBetSum redis.GetUserBetTopUpAmount error! err: (%+v)", err)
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
		l.Errorf("getUserBetSum redis.SetUserTopUpAmount error! err: (%+v)", err)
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

func MapToSlice[T comparable](m map[T]struct{}) []T {
	list := make([]T, 0, len(m))
	for k, _ := range m {
		list = append(list, k)
	}

	return list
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

func promotionGameTypeSync(ctx context.Context, kafka broker.Broker, promo model.Promotion) {
	if promo.Mode != promotion.PromotionMode_PromotionModeGame || len(promo.GameTypeList) == 0 {
		return
	}
	list := make([]mqMsg.GameType, 0, len(promo.GameTypeList))
	for _, gt := range promo.GameTypeList {
		list = append(list, mqMsg.GameType{
			PromotionId: gt.PromotionId,
			Type:        gt.Type,
			SubType:     gt.SubType,
			CreateTime:  gt.CreateTime,
			UpdateTime:  gt.UpdateTime,
		})
	}
	msg := mqMsg.PromotionGameTypeListSync{
		GameTypeList: list,
	}
	bytes, _ := json.Marshal(msg)
	go func() {
		if err := kafka.Publish(mqMsg.TopicPromotionGameTypes, &broker.Message{
			Body: bytes,
		}); err != nil {
			logx.WithContext(ctx).Errorf("promotionGameTypeSync sends to kafka  error! promo(%+v) err(%+v)", promo, err)
		}
	}()
}

func getAvailableLuckyWheelPromotion(l Logic, ctx context.Context, companyId, happenedTime int64) (*model.LuckyWheelPromotion, error) {
	promotions, _, err := l.GetSvcCtx().Dao.PromotionDao().List(ctx,
		db.PromotionCompanyScope(companyId),
		db.EventTimeScope(happenedTime),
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

	luckyWheelPromotion, err := l.GetSvcCtx().Dao.LuckyWheelPromotionDao().GetByPromotionId(ctx, promotions[0].Id)
	if err != nil {
		logx.WithContext(ctx).Errorf("LuckyWheelPromotionDao.GetByPromotionId err: %v", err)
		return nil, err
	}

	return luckyWheelPromotion, nil
}
