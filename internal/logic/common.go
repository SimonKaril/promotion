package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"time"

	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/internal/types"

	"git.168tzi.com/cash/common/mq/kafka"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/plugin/mq/broker"
	kafkaPlugin "git.168tzi.com/cash/common/plugin/mq/kafka"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"github.com/shopspring/decimal"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/promotion/dao/model"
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

func GetStartAndEndOfDaysByTimezone(timezone string, day int32, prom *model.Promotion) (start, end int64) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)

	switch day {
	case 1:
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).UnixMilli()
		end = time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 999000000, loc).UnixMilli()
		return
	case 7:
		eventStartTime := time.UnixMilli(prom.EventStart).In(loc)
		offset := int(time.Monday - now.Weekday())
		if offset > 0 {
			offset -= 7
		}
		weekStart := time.Date(now.Year(), now.Month(), now.Day()+offset, 0, 0, 0, 0, loc)
		// 计算当前周的结束时间（星期日）
		weekEnd := weekStart.AddDate(0, 0, 6).Add(time.Hour*23 + time.Minute*59 + time.Second*59)
		if eventStartTime.After(weekStart) {
			weekStart = eventStartTime
		}
		return weekStart.UnixMilli(), weekEnd.UnixMilli()
	case 30:
		eventStartTime := time.UnixMilli(prom.EventStart).In(loc)
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		// 计算下个月的开始时间，然后减去一秒，得到当前月的结束时间
		monthEnd := monthStart.AddDate(0, 1, 0).Add(-time.Second)
		if eventStartTime.After(monthStart) {
			monthStart = eventStartTime
		}
		return monthStart.UnixMilli(), monthEnd.UnixMilli()
	default:
		return
	}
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
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart expired promotion. invite promotion(%d) update(%+v)", promo.Id, promo)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	// 更新活动结束时间不能早于当前时间
	if time.UnixMilli(end).Before(now) {
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion end time to a time before current time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	// 修改了活动开始时间
	if start != promo.EventStart {
		// 活动开始以后,禁止更新活动开始时间
		if time.UnixMilli(promo.EventStart).Before(now) {
			logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart started promotion event start time not updatable. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
			return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			//活动未开始,开始时间不可早于当前时间（容许一分钟）
			if time.UnixMilli(start).Before(now.Add(-time.Minute)) {
				logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion event start time cannot be earlier than now. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
				return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			} else if time.UnixMilli(start).Before(now.Add(time.Minute)) {
				// 容忍时间误差内替换为服务当前时间
				start = now.UnixMilli()
			}
		}
	}
	if start > end {
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion event end time cannot be earlier than start time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	return start, nil
}

func GetSignInValidatedUpdateEventStart(ctx context.Context, start, end int64, promo *model.Promotion) (int64, *promotion.BaseResponse) {
	now := time.Now()

	// 过期活动不可修改
	if time.UnixMilli(promo.EventEnd).Before(now) {
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart expired promotion. invite promotion(%d) update(%+v)", promo.Id, promo)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}

	// 更新活动结束时间不能早于当前时间
	if time.UnixMilli(end).Before(now) {
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion end time to a time before current time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
		return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	// 修改了活动开始时间
	if start != promo.EventStart {
		// 活动开始以后,禁止更新活动开始时间
		if time.UnixMilli(promo.EventStart).Before(now) {
			logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart started promotion event start time not updatable. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
			return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		} else {
			//活动未开始,开始时间不可早于当前时间（容许一分钟）
			if time.UnixMilli(start).Before(now.Add(-time.Minute)) {
				logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion event start time cannot be earlier than now. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
				return start, packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			}
		}
	}
	if start > end {
		logx.WithContext(ctx).Infof("GetValidatedUpdateEventStart promotion event end time cannot be earlier than start time. invite promotion(%d) event startTime(%d) endTime(%d)", promo.Id, start, end)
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
	for k := range m {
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
			PromotionId:     gt.PromotionId,
			GameCategoryKey: gt.CategoryKey,
			GameTypeKey:     gt.GameTypeKey,
			CreateTime:      gt.CreateTime,
			UpdateTime:      gt.UpdateTime,
		})
	}
	msg := mqMsg.PromotionGameTypeListSync{
		GameTypeList: list,
	}
	bytes, _ := json.Marshal(msg)
	go func() {
		// TODO
		// finance 订阅了该topic,需要同步更新
		if err := kafka.Publish(mqMsg.TopicPromotionGameTypes, &broker.Message{
			Body: bytes,
			Header: map[string]string{
				kafkaPlugin.ShardKey: strconv.FormatInt(promo.Id, 10),
			},
		}); err != nil {
			logx.WithContext(ctx).Errorf("promotionGameTypeSync sends to kafka  error! promo(%+v) err(%+v)", promo, err)
		}
	}()
}

// GetSignedDays 返回已经签到的天数列表（从1开始）
func GetSignedDays(days int64) []int {
	var signed []int
	for i := 0; i < 64; i++ { // int64最多64位
		if days&(1<<i) != 0 {
			signed = append(signed, i+1) // 第 i 位表示第 i+1 天
		}
	}
	return signed
}

// GetUnsignedDays 返回没签到的天数列表（限制最大天数，比如一个月30天）
func GetUnsignedDays(days int64, maxDay int) []int {
	var unsigned []int
	for i := 0; i < maxDay; i++ {
		if days&(1<<i) == 0 {
			unsigned = append(unsigned, i+1)
		}
	}
	return unsigned
}

// MarkSignIn 将指定的 day 签到（置 1），返回更新后的 days
func MarkSignIn(days int64, day int) int64 {
	if day <= 0 || day > 64 {
		return days // 超出范围，不处理
	}
	return days | (1 << (day - 1))
}

func getLastSignedIndex(signDays int64) int {
	if signDays == 0 {
		return -1
	}
	var last int = -1
	for i := 0; i < 64; i++ {
		if signDays&(int64(1)<<uint(i)) != 0 {
			last = i
		}
	}
	return last
}

func PromotionTransactionSync(ctx context.Context, svcCtx *svc.ServiceContext, promotionTransaction model.PromotionTransaction, bk broker.Broker) {
	usersClient := users.NewUsersClient(svcCtx.UsersCli.Conn())
	userInfo, err := usersClient.GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: promotionTransaction.UserId})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId  error! user(%+v) err(%+v)", promotionTransaction.UserId, err)
		return
	}
	if userInfo.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId  error! user(%+v) resp(%+v)", promotionTransaction.UserId, userInfo.BaseResp)
		return
	}
	cmpInfo, err := usersClient.GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userInfo.User.CompanyId})
	if err != nil {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId  error! user(%+v) err(%+v)", promotionTransaction.CompanyId, err)
		return
	}
	if cmpInfo.BaseResp.Code != svcErr.Success {
		logx.WithContext(ctx).Errorf("GetUserInfoByUserId  error! user(%+v) resp(%+v)", promotionTransaction.CompanyId, cmpInfo.BaseResp)
		return
	}
	msg := mqMsg.PromotionTransactionSync{
		PromotionId:   promotionTransaction.PromotionId,
		PromotionType: int8(mqMsg.PromotionType_Promotion),
		CompanyId:     userInfo.User.CompanyId,
		AgentId:       userInfo.User.AgentId,
		UserId:        promotionTransaction.UserId,
		UserType:      int8(userInfo.User.UserType),
		Currency:      promotionTransaction.Currency,
		Amount:        promotionTransaction.Amount,
		CreateTime:    utils.GetLocationFormatTime(cmpInfo.CompanyExtra.Timezone, promotionTransaction.CreateTime),
		TransactionID: promotionTransaction.TransactionId,
	}
	bytes, _ := json.Marshal(msg)
	traceId := trace.GetTraceIdFromContext(ctx)
	shardKey := strconv.FormatInt(promotionTransaction.UserId, 10)
	header := map[string]string{kafka.TraceIdKey: traceId, kafkaPlugin.ShardKey: shardKey}
	go func() {
		if _, _, err := bk.PublishRawJson(mqMsg.TopicPromotionTransaction, &broker.Message{
			Header: header,
			Body:   bytes,
		}); err != nil {
			logx.WithContext(ctx).Errorf("logic.PromotionTransactionSync sends to kafka  error! msg(%+v) err(%+v)", msg, err)
		}
	}()
}

func GetNaturalPeriod(prom *model.LuckyWheelPromotion, currency string) (int32, error) {
	var naturalPeriod int32 = 0
	for _, prize := range prom.LuckyWheelPrizeList {
		if prize.Currency == currency && prize.AwardedResetPeriod > naturalPeriod {
			naturalPeriod = prize.AwardedResetPeriod
		}
	}
	if naturalPeriod == 0 {
		return 0, errors.New("can't find naturalPeriod for currency: " + currency)
	}
	return naturalPeriod, nil
}

func ValidateLastTime(lastTime int64, naturalPeriod int32, timezone string) bool {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		loc = time.UTC
	}
	baseTime := time.UnixMilli(lastTime).In(loc)
	currentTime := time.Now().In(loc)

	switch naturalPeriod {
	case 0:
		return true
	case 1:
		return baseTime.Year() == currentTime.Year() && baseTime.Month() == currentTime.Month() && baseTime.Day() == currentTime.Day()
	case 7:
		lastEventYear, lastEventWeek := baseTime.ISOWeek()
		nowYear, nowWeek := currentTime.ISOWeek()
		return lastEventYear == nowYear && lastEventWeek == nowWeek
	case 30:
		return baseTime.Year() == currentTime.Year() && baseTime.Month() == currentTime.Month()
	}
	return true
}
