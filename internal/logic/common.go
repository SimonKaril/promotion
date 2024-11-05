package logic

import (
	"context"
	"fmt"
	"math/rand"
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

func getUserInfoFromUserIdNoCache(l Logic, userId int64) (*users.User, error) {
	rpcUser, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).GetUserInfoByUserId(l.GetCtx(), &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || rpcUser.BaseResp.Code != svcErr.Success {
		return nil, fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUser)
	}

	return rpcUser.User, err
}

func getUserInfoFromUserId(l Logic, userId int64) (*promotion.UserInfoFull, error) {
	tempUser, err := l.GetSvcCtx().Cache.ReportCache().GetUser(l.GetCtx(), userId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserId redis.GetUser err(%+v)", err)
	}
	if tempUser != nil {
		return tempUser, nil
	}

	rpcUser, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).GetUserInfoByUserId(l.GetCtx(), &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || rpcUser.BaseResp.Code != svcErr.Success {
		return &promotion.UserInfoFull{}, fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUser)
	}
	userInfo := &promotion.UserInfoFull{
		User: &promotion.UserInfo{
			Name:    rpcUser.User.NickName,
			Account: rpcUser.User.Account,
			Id:      rpcUser.User.Id,
		},
		Currencies: rpcUser.User.OpenCurrency,
	}

	err = l.GetSvcCtx().Cache.ReportCache().SetUser(l.GetCtx(), userInfo)
	if err != nil {
		return nil, err
	}

	return userInfo, err
}

func getUserInfoFromUserIds(l Logic, userIds map[int64]struct{}) ([]*promotion.UserInfoFull, error) {
	userInfoFulls := make([]*promotion.UserInfoFull, 0, len(userIds))
	needRequestUserIds := make([]int64, 0)
	for id := range userIds {
		tempUser, err := l.GetSvcCtx().Cache.ReportCache().GetUser(l.GetCtx(), id)
		if err != nil {
			logx.Errorf("getUserInfoFromUserIds redis.GetUser err(%+v)", err)
		}
		if tempUser != nil {
			userInfoFulls = append(userInfoFulls, tempUser)
		} else {
			needRequestUserIds = append(needRequestUserIds, id)
		}
	}

	if len(needRequestUserIds) == 0 {
		return userInfoFulls, nil
	}

	rpcUsers, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).ListUser(l.GetCtx(), &users.ListUserRequest{UserId: needRequestUserIds})
	if err != nil || rpcUsers.BaseResp.Code != svcErr.Success {
		return userInfoFulls, fmt.Errorf("userClient.GetUserInfoByUserId error! err(%+v) resp(%+v)", err, rpcUsers)
	}

	for _, u := range rpcUsers.UserList {
		userInfo := promotion.UserInfoFull{
			User: &promotion.UserInfo{
				Name:       u.NickName,
				Account:    u.Account,
				Id:         u.Id,
				AgentLevel: u.AgentLevel,
			},
			Currencies: u.OpenCurrency,
		}
		userInfoFulls = append(userInfoFulls, &userInfo)
		err := l.GetSvcCtx().Cache.ReportCache().SetUser(l.GetCtx(), &userInfo)
		if err != nil {
			logx.Errorf("getUserInfoFromUserIds redis.SetUser err(%+v)", err)
		}
	}

	return userInfoFulls, err
}

func makeUsersInfo(l Logic, userIds []int64) ([]*promotion.UserInfoFull, error) {
	userInfos := make([]*promotion.UserInfoFull, 0, len(userIds))
	for _, userId := range userIds {
		u := &promotion.UserInfoFull{
			User: &promotion.UserInfo{
				Name:    getRandomValue(userId, "name"),
				Account: getRandomValue(userId, "account"),
				Id:      userId,
			},
			Currencies: []string{"USD", "RMY"},
		}
		err := l.GetSvcCtx().Cache.ReportCache().SetUser(l.GetCtx(), u)
		if err != nil {
			return userInfos, err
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
