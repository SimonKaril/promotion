package logic

import (
	"context"
	"errors"
	"fmt"
	"math"

	"git.168tzi.com/cash/common/protocol/users"

	"git.168tzi.com/cash/common/protocol/userGroup"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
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
	title := ""
	if _, ok := in.LocalizedContents["zh-CN"]; ok {
		title = in.LocalizedContents["zh-CN"].Title
	}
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
		Title:                title,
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
	if in.Promotion.CompanyId == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
	}
	in.EBulkRewardsConfig.CompanyId = in.Promotion.CompanyId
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
	title := ""
	if _, ok := u.LocalizedContents["zh-CN"]; ok {
		title = u.LocalizedContents["zh-CN"].Title
	}
	target.Title = title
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

// listMemberBankTypeKeyToID 分页拉取公司下全部会员银行类型配置，得到 type（与会员 currentType 一致）-> 配置主键 id
func listMemberBankTypeKeyToID(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64) (map[string]int64, error) {
	if companyId <= 0 {
		return map[string]int64{}, nil
	}
	cli := userGroup.NewBankTypeClient(svcCtx.UserGroupCli.Conn())
	out := make(map[string]int64)
	page := int64(1)
	const pageSize int64 = 1000
	for {
		resp, err := cli.ListMemberBankTypeConfig(ctx, &userGroup.ListMemberBankTypeConfigRequest{
			CompanyId: companyId,
			Status:    userGroup.BankTypeStatus_BankTypeUnkonwn,
			Pagination: &userGroup.Pagination{
				Page:     page,
				PageSize: pageSize,
			},
		})
		if err != nil {
			return nil, err
		}
		if resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
			code := int32(0)
			if resp != nil && resp.GetBaseResp() != nil {
				code = resp.GetBaseResp().GetCode()
			}
			return nil, fmt.Errorf("ListMemberBankTypeConfig code=%d", code)
		}
		for _, cfg := range resp.GetConfigs() {
			if cfg == nil {
				continue
			}
			key := cfg.GetType()
			if key != "" {
				out[key] = cfg.GetId()
			}
		}
		if int64(len(resp.GetConfigs())) < pageSize {
			break
		}
		page++
	}
	return out, nil
}

// FillEBulkAwardsBankTypeListIDs 根据 userGroup 银行类型配置，把各档 award.bankTypeList 对应的 id 写入 award.bankTypeListId（JSON 存库）
func FillEBulkAwardsBankTypeListIDs(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64, eb *model.EBulkRewardsConfig) *promotion.BaseResponse {
	if eb == nil {
		return nil
	}
	awards := eb.Award.Data()
	need := false
	for i := range awards {
		if len(awards[i].BankTypeList) > 0 {
			need = true
			break
		}
	}
	if !need {
		return nil
	}
	typeToID, err := listMemberBankTypeKeyToID(ctx, svcCtx, companyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("FillEBulkAwardsBankTypeListIDs ListMemberBankTypeConfig err: %v", err)
		return packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}
	for i := range awards {
		if len(awards[i].BankTypeList) == 0 {
			continue
		}
		ids := make([]int64, 0, len(awards[i].BankTypeList))
		for _, s := range awards[i].BankTypeList {
			key := s
			id, ok := typeToID[key]
			if !ok {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
			}
			ids = append(ids, id)
		}
		awards[i].BankTypeListId = ids
	}
	eb.Award = datatypes.NewJSONType(awards)
	return nil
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
	now := time.Now().UnixMilli()
	if in.CompanyId > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.company_id = ?", in.CompanyId)
		})
	}
	if in.Status == promotion.BulkRewardsStatus_Collected {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion_ebulk_rewards_config.status = ?", in.Status)
		})
	}
	if in.Status == promotion.BulkRewardsStatus_Cancel {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.event_start >= ? and promotion_ebulk_rewards_config.status = 2", now)
		})
	}
	if in.Status == promotion.BulkRewardsStatus_Collect {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.event_start <= ? and promotion.event_end > ? and promotion_ebulk_rewards_config.status = 2", now, now)
		})
	}

	if in.Status == promotion.BulkRewardsStatus_Expired {
		now := time.Now().UnixMilli()
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("promotion.event_end < ? and promotion_ebulk_rewards_config.status = 2", now)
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

func bulkRewardsVipLevelIDsFromAwards(awards []model.AwardConfig) []int64 {
	seen := make(map[int64]struct{})
	out := make([]int64, 0)
	for i := range awards {
		for _, v := range awards[i].VipList {
			id := int64(v)
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func bulkRewardsBankTypeConfigIDsFromAwards(awards []model.AwardConfig) []int64 {
	seen := make(map[int64]struct{})
	out := make([]int64, 0)
	for i := range awards {
		for _, id := range awards[i].BankTypeListId {
			if id <= 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func countMembersByVipLevelIDs(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64, vipLevelIDs []int64) int64 {
	if companyId <= 0 || len(vipLevelIDs) == 0 {
		return 0
	}
	resp, err := userGroup.NewMemberVipClient(svcCtx.UserGroupCli.Conn()).ListMemberByVipLevelIDs(ctx, &userGroup.ListMemberByVipLevelIDsRequest{
		CompanyId:   companyId,
		VipLevelIds: vipLevelIDs,
		Pagination: &userGroup.Pagination{
			Page:     1,
			PageSize: 1,
		},
	})

	if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		logx.WithContext(ctx).Errorf("countMembersByVipLevelIDs err=%v", err)
		return 0
	}

	if resp.GetPagination() != nil {
		return resp.GetPagination().GetTotal()
	}
	return 0
}

func countMembersByBankConfigIDs(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64, bankIDs []int64) int64 {
	if companyId <= 0 || len(bankIDs) == 0 {
		return 0
	}
	resp, err := userGroup.NewBankTypeClient(svcCtx.UserGroupCli.Conn()).ListMemberIdsByBankIds(ctx, &userGroup.ListMemberIdsByBankIdsRequest{
		CompanyId: companyId,
		BankIds:   bankIDs,
		Pagination: &userGroup.Pagination{
			Page:     1,
			PageSize: 1,
		},
	})

	if err != nil || resp == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		logx.WithContext(ctx).Errorf("countMembersByBankConfigIDs page=%d err=%v", err)
		return 0
	}
	if resp.GetPagination() != nil {
		return resp.GetPagination().GetTotal()
	}
	return 0
}

func bulkRewardsClaimedUserCount(ctx context.Context, svcCtx *svc.ServiceContext, companyId, promotionId int64) int64 {
	if companyId <= 0 || promotionId <= 0 {
		return 0
	}
	scopes := []db.Scopef{
		db.PromotionCompanyScope(companyId),
		db.PromotionSourceScope(promEnum.PromotionAwardSourceBulkRewards),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeBulkRewards)),
		db.PromotionIdsInScope([]int64{promotionId}),
	}
	n, err := svcCtx.Dao.PromotionTransactionDao().CountWithScope(ctx, scopes...)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewardsClaimedUserCount promotionId=%d err=%v", promotionId, err)
		return 0
	}
	return n
}

func int64ToInt32Clamp(n int64) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < math.MinInt32 {
		return math.MinInt32
	}
	return int32(n)
}

func bulkRewardsItemToProto(ctx context.Context, svcCtx *svc.ServiceContext, row *model.EBulkRewardsConfig, withNumbers bool, actualNum int64) *promotion.BulkRewardsPromotion {
	var nums []model.EBulkRewardsConfigNumbers
	if withNumbers {
		nums = row.Numbers
	}
	var expectedNum int64
	switch row.DistributionGroup {
	case promotion.BulkRewardsDistributionGroup_Pecified:
		expectedNum = int64(len(row.Numbers))
	case promotion.BulkRewardsDistributionGroup_All:
		awards := row.Award.Data()
		expectedNum = countMembersByVipLevelIDs(ctx, svcCtx, row.CompanyId, bulkRewardsVipLevelIDsFromAwards(awards))
	case promotion.BulkRewardsDistributionGroup_MemberBankType:
		awards := row.Award.Data()
		expectedNum = countMembersByBankConfigIDs(ctx, svcCtx, row.CompanyId, bulkRewardsBankTypeConfigIDsFromAwards(awards))
	}

	cfg := dto.BulkRewardsEBulkConfigDto(row, nums, row.Promotion)
	cfg.ExpectedNum = int64ToInt32Clamp(expectedNum)
	cfg.ActualNum = int64ToInt32Clamp(actualNum)

	return &promotion.BulkRewardsPromotion{
		BulkRewardsConfig: cfg,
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

func CheckAward(svcCtx *svc.ServiceContext, ctx context.Context, in *promotion.EBulkRewardsConfig) (*promotion.BaseResponse, []string, error) {
	allVipCheck := map[int32]struct{}{}
	allBankType := map[string]struct{}{}
	in.Numbers = []*promotion.ConfigNumbers{}
	var bankTypeList []string
	if in == nil || in.Award == nil || len(in.Award) == 0 {
		return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
	}
	if in.CollectionMode == promotion.BulkRewardsCollectionMode_Scheduled {
		if in.CronTime == "" {
			return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
		}
	}
	for kAward, award := range in.Award {
		if in.DistributionMode == promotion.BulkRewardsDistributionMode_Fixed {
			fixedAmount, _ := decimal.NewFromString(award.FixedAmount)
			if fixedAmount.Cmp(decimal.Zero) <= 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
		} else if in.DistributionMode == promotion.BulkRewardsDistributionMode_Random {
			minAmount, _ := decimal.NewFromString(award.MinRandomAmount)
			maxAmount, _ := decimal.NewFromString(award.MaxRandomAmount)
			if minAmount.Cmp(decimal.Zero) <= 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
			if minAmount.Cmp(maxAmount) > 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
		}
		if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_Pecified {
			if award.Url == "" {
				logx.WithContext(ctx).Error("award.Url is empty")
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
			list, errs := GetMembers(svcCtx, ctx, award.Url, in.CompanyId, int32(kAward))
			if errs != nil || len(list) == 0 {
				logx.WithContext(ctx).Error("GetMembers err : %v %v %v", errs, award.Url, len(list))
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
			logx.WithContext(ctx).Infof("GetMembers list : %v len:%v", list, len(list))
			in.Numbers = append(in.Numbers, list...)
		} else if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_All {
			if len(award.VipList) == 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
			for _, vip := range award.VipList {
				if _, ok := allVipCheck[vip]; ok {
					return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
				}
				allVipCheck[vip] = struct{}{}
			}
		} else if in.DistributionGroup == promotion.BulkRewardsDistributionGroup_MemberBankType {
			if len(award.BankTypeList) == 0 {
				return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
			}
			for _, bankType := range award.BankTypeList {
				if _, ok := allBankType[bankType]; ok {
					return packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt), bankTypeList, nil
				}
				allBankType[bankType] = struct{}{}
			}
		}
	}
	for k, _ := range allBankType {
		bankTypeList = append(bankTypeList, k)
	}
	return nil, bankTypeList, nil
}

func GetMembers(svcCtx *svc.ServiceContext, ctx context.Context, url string, companyId int64, subscript int32) ([]*promotion.ConfigNumbers, error) {
	var numbers []*promotion.ConfigNumbers
	resNumber, err := GetExcelData(svcCtx.Config.S3Config.DownloadDomain + url)
	if err != nil {
		return numbers, err
	}

	var names []string
	for k, v := range resNumber {
		if k == 0 {
			continue // 跳过表头
		}
		if len(v) > 0 && v[0] != "" {
			names = append(names, v[0])
		}
	}

	// 3. 将 names 切分成每组最多 500 个的二维数组
	var namesGrpc [][]string
	for i := 0; i < len(names); i += batchSize {
		end := i + batchSize
		if end > len(names) {
			end = len(names)
		}
		// 使用切片表达式进行分片
		namesGrpc = append(namesGrpc, names[i:end])
	}
	logx.WithContext(ctx).Infof("names : %v", namesGrpc)
	//查询用户id
	for _, v := range namesGrpc {
		if len(v) == 0 {
			continue
		}
		resUsers, errs := users.NewUsersClient(svcCtx.UserGroupCli.Conn()).ListUserInfoByAccounts(ctx, &users.ListUserInfoByAccountsRequest{
			CompanyId: companyId,
			Accounts:  v,
			Pagination: &users.Pagination{
				Page:     1,
				PageSize: int64(batchSize),
			},
		})
		if errs != nil {
			if errors.Is(errs, gorm.ErrRecordNotFound) {
				continue
			}
			logx.WithContext(ctx).Errorf("GetUserInfoByAccounts err : %v %v %v", errs, v, err)
			return numbers, err
		}
		if resUsers != nil && len(resUsers.Users) > 0 {
			for _, userOne := range resUsers.Users {
				numbers = append(numbers, &promotion.ConfigNumbers{
					UserId:    userOne.Id,
					AgentId:   userOne.AgentId,
					Subscript: subscript,
				})
			}
		}
	}
	return numbers, nil
}

func getTransactionCountByPromotionIds(svcCtx *svc.ServiceContext, ctx context.Context, promotionIds []int64) (promotionIdToCountMap map[int64]int64, err error) {
	var transactionCounts []model.PromotionTransactionCountExt
	if len(promotionIds) == 0 {
		return promotionIdToCountMap, nil
	}
	transactionCounts, err = svcCtx.Dao.PromotionTransactionDao().Counts(ctx,
		db.PromotionIdsInScope(promotionIds),
		db.Groups("promotion_id"),
		db.Selects("COUNT(*) as count", "promotion_id"),
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("getTransactionCount failed: %+v, promotionIds: %v", err, promotionIds)
		return
	}

	promotionIdToCountMap = make(map[int64]int64)
	for _, tCount := range transactionCounts {
		promotionIdToCountMap[tCount.PromotionId] = tCount.Count
	}

	return
}
