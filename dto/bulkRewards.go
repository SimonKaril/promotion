package dto

import (
	"strings"
	"time"

	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
)

func ParseDecimalString(s string) decimal.Decimal {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func awardConfigToProto(a model.AwardConfig) *promotion.AwardConfig {
	vips := make([]int32, 0, len(a.VipList))
	for _, v := range a.VipList {
		vips = append(vips, int32(v))
	}
	return &promotion.AwardConfig{
		VipList:         vips,
		FixedAmount:     a.FixedAmount.String(),
		MinRandomAmount: a.MinRandomAmount.String(),
		MaxRandomAmount: a.MaxRandomAmount.String(),
		FlowRate:        a.FlowRate.String(),
		BankTypeList:    a.BankTypeList,
		Url:             a.Url,
	}
}

func AwardConfigFromProto(a *promotion.AwardConfig) model.AwardConfig {
	if a == nil {
		return model.AwardConfig{}
	}
	vips := make([]int, 0, len(a.GetVipList()))
	for _, v := range a.GetVipList() {
		vips = append(vips, int(v))
	}
	return model.AwardConfig{
		VipList:         vips,
		FixedAmount:     ParseDecimalString(a.GetFixedAmount()),
		MinRandomAmount: ParseDecimalString(a.GetMinRandomAmount()),
		MaxRandomAmount: ParseDecimalString(a.GetMaxRandomAmount()),
		FlowRate:        ParseDecimalString(a.GetFlowRate()),
		BankTypeList:    a.GetBankTypeList(),
		Url:             a.GetUrl(),
	}
}

// BulkRewardsEBulkConfigDto 将 DB 模型转为 proto；numbers 传 nil 则不带名单
func BulkRewardsEBulkConfigDto(m *model.EBulkRewardsConfig, numbers []model.EBulkRewardsConfigNumbers) *promotion.EBulkRewardsConfig {
	if m == nil {
		return nil
	}
	awards := m.Award.Data()
	outAwards := make([]*promotion.AwardConfig, 0, len(awards))
	for i := range awards {
		outAwards = append(outAwards, awardConfigToProto(awards[i]))
	}
	var nums []*promotion.ConfigNumbers
	if numbers != nil {
		nums = make([]*promotion.ConfigNumbers, 0, len(numbers))
		for i := range numbers {
			nums = append(nums, &promotion.ConfigNumbers{
				UserId:  numbers[i].UserId,
				AgentId: numbers[i].AgentId,
			})
		}
	}
	st := int32(m.Status)
	if st == 0 {
		st = 1
	}
	expectedNum := 0

	if m.DistributionGroup == promotion.BulkRewardsDistributionGroup_Pecified {
		expectedNum = len(nums)
	}
	return &promotion.EBulkRewardsConfig{
		Id:                m.Id,
		PromotionId:       m.PromotionId,
		CompanyId:         m.CompanyId,
		CreateBy:          m.CreateBy,
		UpdateBy:          m.UpdateBy,
		CreateById:        m.CreateById,
		UpdateById:        m.UpdateById,
		DistributionGroup: m.DistributionGroup,
		DistributionMode:  m.DistributionMode,
		CollectionMode:    m.CollectionMode,
		SiteMessage:       m.SiteMessage,
		SiteMessageSwitch: int32(m.SiteMessageSwitch),
		Currency:          m.Currency,
		Status:            m.Status,
		Award:             outAwards,
		Numbers:           nums,
		ExpectedNum:       int32(expectedNum),
	}
}

// BulkRewardsEBulkFromProto 新建或更新时从 proto 填充可写字段（不含主键、promotionId 由调用方设置）
func BulkRewardsEBulkFromProto(p *promotion.EBulkRewardsConfig, promotionId, companyId int64) *model.EBulkRewardsConfig {
	if p.DistributionGroup == promotion.BulkRewardsDistributionGroup_Pecified {

	}
	awards := make([]model.AwardConfig, 0, len(p.GetAward()))
	for _, a := range p.GetAward() {
		awards = append(awards, AwardConfigFromProto(a))
	}
	return &model.EBulkRewardsConfig{
		Id:                p.GetId(),
		PromotionId:       promotionId,
		CompanyId:         companyId,
		CreateBy:          p.GetCreateBy(),
		UpdateBy:          p.GetUpdateBy(),
		CreateById:        p.GetCreateById(),
		UpdateById:        p.GetUpdateById(),
		Status:            p.GetStatus(),
		DistributionGroup: p.GetDistributionGroup(),
		DistributionMode:  p.GetDistributionMode(),
		CollectionMode:    p.GetCollectionMode(),
		SiteMessage:       p.GetSiteMessage(),
		SiteMessageSwitch: int8(p.GetSiteMessageSwitch()),
		Currency:          p.GetCurrency(),
		Award:             datatypes.NewJSONType(awards),
	}
}

func BulkRewardsNumbersFromProto(promotionId, companyId int64, nums []*promotion.ConfigNumbers) []*model.EBulkRewardsConfigNumbers {
	if len(nums) == 0 {
		return nil
	}
	out := make([]*model.EBulkRewardsConfigNumbers, 0, len(nums))
	nowTime := time.Now().UnixMilli()
	for _, n := range nums {
		if n == nil {
			continue
		}
		out = append(out, &model.EBulkRewardsConfigNumbers{
			PromotionId: promotionId,
			UserId:      n.GetUserId(),
			AgentId:     n.GetAgentId(),
			CompanyId:   companyId,
			CreatedAt:   nowTime,
		})
	}
	return out
}
