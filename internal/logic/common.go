package logic

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/zeromicro/go-zero/core/logx"
	"time"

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
