package logic

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func bulkRewardsPromotionFromCreate(in *promotion.PromotionCreate) (model.Promotion, error) {
	var daily datatypes.JSON
	prom := model.Promotion{
		Key:                  int32(promotion.PromotionType_PromotionTypeBulkRewards),
		CompanyId:            in.CompanyId,
		EventStart:           in.EventStart,
		EventEnd:             in.EventEnd,
		MemberCreateStart:    in.MemberCreateStart,
		MemberCreateEnd:      in.MemberCreateEnd,
		CurrencyCode:         datatypes.NewJSONSlice(in.CurrencyCode),
		TypeList:             datatypes.NewJSONSlice(in.TypeList),
		BankTypeList:         in.BankTypeList,
		Sort:                 in.Sort,
		DailyPromotionLimit:  daily,
		Mode:                 promotion.PromotionMode_PromotionModeCash,
		Join:                 promotion.PromotionJoinType_PromotionJoinTypeDefault,
		RequireEveryCurrency: in.RequireEveryCurrency,
		AutoLottery:          in.AutoLottery,
		Extra:                datatypes.NewJSONType(dto.LocalizedContentsDto(in.LocalizedContents)),
		MemberType:           6,
		ShowSwitch:           false,
		GameTypeList:         []model.GameType{},
	}
	return prom, nil
}

func validateBulkRewardsCreate(in *promotion.CreateBulkRewardsPromotionRequest) *promotion.BaseResponse {
	if in.Promotion == nil {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	if time.UnixMilli(in.Promotion.EventStart).Before(time.Now()) {
		in.Promotion.EventStart = time.Now().UnixMilli()
	}
	if in.Promotion.EventEnd <= in.Promotion.EventStart {
		return packageBaseResponse(svcErr.SvcErrorEventTimeIsInvalid, svcErr.ErrorEventTimeIsInvalid)
	}
	if in.EBulkRewardsConfig == nil || in.EBulkRewardsConfig.Award == nil || len(in.EBulkRewardsConfig.Award) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	return nil
}

func applyPromotionUpdate(target *model.Promotion, u *promotion.PromotionUpdate) {
	if u == nil {
		return
	}
	if u.EventStart != 0 {
		target.EventStart = u.EventStart
	}
	if u.EventEnd != 0 {
		target.EventEnd = u.EventEnd
	}
	if len(u.CurrencyCode) > 0 {
		target.CurrencyCode = datatypes.NewJSONSlice(u.CurrencyCode)
	}
	if len(u.BankTypeList) > 0 {
		target.BankTypeList = u.BankTypeList
	}
	if u.Sort != 0 {
		target.Sort = u.Sort
	}
	if len(u.LocalizedContents) > 0 {
		target.Extra = datatypes.NewJSONType(dto.LocalizedContentsDto(u.LocalizedContents))
	}
}

func mergeEBulkRow(existing *model.EBulkRewardsConfig, p *promotion.EBulkRewardsConfig) {
	if p == nil {
		return
	}
	merged := dto.BulkRewardsEBulkFromProto(p, existing.PromotionId, existing.CompanyId)
	merged.Id = existing.Id
	merged.PromotionId = existing.PromotionId
	*existing = *merged
}

func listBulkRewardsScopes(in *promotion.ListBulkRewardsPromotionRequest) []db.Scopef {
	scopes := []db.Scopef{
		db.PaginationScope(pageTo(in.Pagination)),
		db.EBulkRewardsJoinPromotionScope(),
		db.EBulkRewardsListOrderScope(),
	}
	pStatus := promotion.BulkRewardsStatus(in.Status)
	if in.CompanyId > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.company_id = ?", in.CompanyId)
		})
	}
	if pStatus == promotion.BulkRewardsStatus_Collected ||
		pStatus == promotion.BulkRewardsStatus_Cancel || pStatus == promotion.BulkRewardsStatus_Collect {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.status = ?", in.Status)
		})
	}
	if pStatus == promotion.BulkRewardsStatus_Expired {
		now := time.Now().UnixMilli()
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.event_end < ?", now)
		})
	}
	if in.CreateBy != "" {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.create_by = ?", in.CreateBy)
		})
	}
	if in.StartTimeStamp > 0 && in.EndTimeStamp > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.create_time >= ? AND promotion.create_time <= ?", in.StartTimeStamp, in.EndTimeStamp)
		})
	}
	if in.ActivityTime > 0 {
		ts := in.ActivityTime
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.event_start <= ? AND promotion.event_end >= ?", ts, ts)
		})
	}
	if len(in.PromotionIds) > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.promotion_id IN ?", in.PromotionIds)
		})
	}
	if q := strings.TrimSpace(in.TaskNameOrId); q != "" {
		if id, err := strconv.ParseInt(q, 10, 64); err == nil {
			scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
				return d.Where("promotion_ebulk_rewards_config.promotion_id = ?", id)
			})
		} else {
			pat := "%" + q + "%"
			scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
				return d.Where("promotion.title LIKE ?", pat)
			})
		}
	}
	return scopes
}

func bulkRewardsItemToProto(row *model.EBulkRewardsConfig, withNumbers bool) *promotion.BulkRewardsPromotion {
	var nums []model.EBulkRewardsConfigNumbers
	if withNumbers {
		nums = row.Numbers
	}
	return &promotion.BulkRewardsPromotion{
		BulkRewardsConfig: dto.BulkRewardsEBulkConfigDto(row, nums),
		Promotion:         dto.PromotionDto(&row.Promotion),
	}
}

func replaceBulkRewardNumbers(ctx context.Context, svcCtx *svc.ServiceContext, promotionId, companyId int64, nums []*promotion.ConfigNumbers) error {
	if err := svcCtx.Dao.EBulkRewardsConfigNumbersDao().DeleteByPromotionId(ctx, promotionId); err != nil {
		return err
	}
	rows := dto.BulkRewardsNumbersFromProto(promotionId, companyId, nums)
	if len(rows) == 0 {
		return nil
	}
	return svcCtx.Dao.EBulkRewardsConfigNumbersDao().BatchCreate(ctx, rows)
}

// GetExcelData 获取excel文件内容
func GetExcelData(fileURL string) ([][]string, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
	}
	// 使用该 client 发起请求
	resp, err := client.Get(fileURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("载失败，状态码:%v", resp.StatusCode)
	}

	f, err := excelize.OpenReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("载失败，状态码:%v", err.Error())
	}
	defer f.Close()

	sheetName := f.GetSheetName(0)
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func CheckAward(svcCtx *svc.ServiceContext, ctx context.Context, in *promotion.EBulkRewardsConfig) (*promotion.BaseResponse, error) {
	allVipCheck := map[int32]struct{}{}
	allBankType := map[string]struct{}{}
	if in == nil || in.Award == nil || len(in.Award) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
	}
	for kAward, award := range in.Award {
		if in.DistributionMode == promotion.BulkRewardsDistributionMode_Fixed {
			fixedAmount, _ := decimal.NewFromString(award.FixedAmount)
			if fixedAmount.Cmp(decimal.Zero) <= 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
		} else if in.DistributionMode == promotion.BulkRewardsDistributionMode_Random {
			minAmount, _ := decimal.NewFromString(award.MinRandomAmount)
			maxAmount, _ := decimal.NewFromString(award.MaxRandomAmount)
			if minAmount.Cmp(decimal.Zero) <= 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
			if minAmount.Cmp(maxAmount) > 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
		}
		if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_Pecified {
			if award.Url == "" {
				logx.WithContext(ctx).Error("award.Url is empty")
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
			list, errs := GetMembers(svcCtx.Config.S3Config.DownloadDomain+award.Url, int32(kAward))
			if errs != nil || len(list) == 0 {
				logx.WithContext(ctx).Error("GetMembers err : %v %v %v", errs, award.Url, len(list))
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
			in.Numbers = append(in.Numbers, list...)
		} else if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_All {
			if len(award.VipList) == 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
			for _, vip := range award.VipList {
				if _, ok := allVipCheck[vip]; ok {
					return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
				}
				allVipCheck[vip] = struct{}{}
			}
		} else if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_MemberBankType {
			if len(award.BankTypeList) == 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
			}
			for _, bankType := range award.BankTypeList {
				if _, ok := allBankType[bankType]; ok {
					return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), nil
				}
				allBankType[bankType] = struct{}{}
			}
		}
	}
	return nil, nil
}

func GetMembers(url string, subscript int32) ([]*promotion.ConfigNumbers, error) {
	var numbers []*promotion.ConfigNumbers
	resNumber, err := GetExcelData(url)
	if err != nil {
		return numbers, err
	}

	var names []string
	for _, v := range resNumber {
		if len(v) > 0 {
			names = append(names, v[0])
		}
	}
	//查询用户id
	return numbers, nil
}
