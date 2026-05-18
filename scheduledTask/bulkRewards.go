package scheduledTask

import (
	"context"
	"git.168tzi.com/cash/promotion/subscriber"
	"time"

	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/userGroup"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	promotionpb "git.168tzi.com/cash/promotion/types/promotion"
	promutils "git.168tzi.com/cash/promotion/utils"

	"github.com/zeromicro/go-zero/core/logx"
)

const bulkRewardsCronLockKey = "cash:promotion:bulkRewards:cronjob"

type bulkRewardsPromotionTask struct {
	svcCtx *svc.ServiceContext
}

func (t *bulkRewardsPromotionTask) GetSvcCtx() *svc.ServiceContext {
	return t.svcCtx
}

func (t *bulkRewardsPromotionTask) run() {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{
		TraceID: instrument.RandString(32),
		SpanID:  instrument.RandString(16),
	})
	lock, err := promutils.CommonLock(t, ctx, bulkRewardsCronLockKey)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards task lock err: %v", err)
		return
	}
	defer promutils.Unlock(ctx, lock)

	now := time.Now().UnixMilli()
	rows, err := t.svcCtx.Dao.EBulkRewardsConfigDao().ListWithPromotion(ctx,
		db.EBulkRewardsJoinPromotionScope(),
		db.PromotionEventOverlapWindowScope(now, now),
		db.EBulkRewardsScheduledDispatchScope(int32(promotionpb.BulkRewardsCollectionMode_Scheduled)),
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards ListWithPromotion err: %v", err)
		return
	}
	if len(rows) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards task: no scheduled bulk reward promotions in window")
		return
	}

	logx.WithContext(ctx).Infof("bulkRewards task: processing %d promotion(s)", len(rows))
	companyCache := newCompanyOtherInfoCache(t.svcCtx)
	for i := range rows {
		row := &rows[i]
		companyOtherInfo, err := companyCache.get(ctx, row.CompanyId)
		if err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards GetCompanyOtherInfo companyId=%d err: %v", row.CompanyId, err)
			continue
		}
		t.processConfig(ctx, row, companyOtherInfo)
	}
}

type companyOtherInfoCache struct {
	svcCtx *svc.ServiceContext
	data   map[int64]*system.CompanyOtherInfo
}

func newCompanyOtherInfoCache(svcCtx *svc.ServiceContext) *companyOtherInfoCache {
	return &companyOtherInfoCache{svcCtx: svcCtx, data: make(map[int64]*system.CompanyOtherInfo)}
}

func (c *companyOtherInfoCache) get(ctx context.Context, companyId int64) (*system.CompanyOtherInfo, error) {
	if info, ok := c.data[companyId]; ok {
		return info, nil
	}
	info, err := subscriber.LoadCompanyOtherInfo(ctx, c.svcCtx, companyId)
	if err != nil {
		return nil, err
	}
	c.data[companyId] = info
	return info, nil
}

func (t *bulkRewardsPromotionTask) processConfig(ctx context.Context, row *model.EBulkRewardsConfig, companyOtherInfo *system.CompanyOtherInfo) {
	awards := row.Award.Data()
	if len(awards) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d: empty award", row.PromotionId)
		return
	}
	prom := &row.Promotion
	idx := subscriber.BuildBulkRewardsAwardIndex(awards)

	switch row.DistributionGroup {
	case promotionpb.BulkRewardsDistributionGroup_Pecified:
		if err := t.ensureNumbers(ctx, row); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards load numbers promotionId=%d err: %v", row.PromotionId, err)
			return
		}
		t.dispatchSpecified(ctx, row, prom, awards, idx, companyOtherInfo)
	case promotionpb.BulkRewardsDistributionGroup_All:
		t.dispatchAllMembers(ctx, row, prom, idx, companyOtherInfo)
	case promotionpb.BulkRewardsDistributionGroup_MemberBankType:
		t.dispatchMemberBankType(ctx, row, prom, idx, companyOtherInfo)
	default:
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d: unknown distribution group %v", row.PromotionId, row.DistributionGroup)
	}
}

func (t *bulkRewardsPromotionTask) ensureNumbers(ctx context.Context, row *model.EBulkRewardsConfig) error {
	if len(row.Numbers) > 0 {
		return nil
	}
	nums, err := t.svcCtx.Dao.EBulkRewardsConfigNumbersDao().ListByPromotionId(ctx, []int64{row.PromotionId})
	if err != nil {
		return err
	}
	row.Numbers = nums
	return nil
}

func (t *bulkRewardsPromotionTask) dispatchSpecified(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, awards []model.AwardConfig, idx subscriber.BulkRewardsAwardIndex, companyOtherInfo *system.CompanyOtherInfo) {
	for _, n := range row.Numbers {
		if n.UserId <= 0 {
			continue
		}
		awardIdx := int(n.Subscript)
		if awardIdx < 0 || awardIdx >= len(awards) {
			awardIdx = 0
		}
		claim := subscriber.BuildBulkRewardsUserClaim(ctx, t.svcCtx, n.UserId, row.CompanyId)
		if err := subscriber.GrantIfEligible(t.svcCtx, ctx, row, prom, n.UserId, &awards[awardIdx], companyOtherInfo, claim); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", n.UserId, row.PromotionId, err)
		}
	}
}

func (t *bulkRewardsPromotionTask) dispatchAllMembers(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, idx subscriber.BulkRewardsAwardIndex, companyOtherInfo *system.CompanyOtherInfo) {
	vipLevelIDs := idx.DistinctVipLevelIDs()
	if len(vipLevelIDs) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d distribution=all: no vip levels in award config", row.PromotionId)
		return
	}
	t.iterateMembersByVipLevelIDs(ctx, row.CompanyId, vipLevelIDs, func(userId, currentLevelID int64) {
		ac := idx.AwardForVip(currentLevelID)
		if ac == nil {
			return
		}
		claim := subscriber.LevelAndBankType{VipID: currentLevelID, VipLevel: int(currentLevelID)}
		if err := subscriber.GrantIfEligible(t.svcCtx, ctx, row, prom, userId, ac, companyOtherInfo, claim); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", userId, row.PromotionId, err)
		}
	})
}

func (t *bulkRewardsPromotionTask) dispatchMemberBankType(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, idx subscriber.BulkRewardsAwardIndex, companyOtherInfo *system.CompanyOtherInfo) {
	for _, bankID := range idx.DistinctBankIDs() {
		ac := idx.AwardForBank(bankID)
		if ac == nil {
			continue
		}
		t.iterateMemberIDsByBankIDs(ctx, row.CompanyId, []int64{bankID}, func(userId int64) {
			claim := subscriber.LevelAndBankType{BankTypeID: bankID}
			if err := subscriber.GrantIfEligible(t.svcCtx, ctx, row, prom, userId, ac, companyOtherInfo, claim); err != nil {
				logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", userId, row.PromotionId, err)
			}
		})
	}
}

func (t *bulkRewardsPromotionTask) iterateMemberIDsByBankIDs(ctx context.Context, companyId int64, bankIDs []int64, fn func(userId int64)) {
	if companyId <= 0 || len(bankIDs) == 0 {
		return
	}
	const pageSize int64 = 500
	page := int64(1)
	cli := userGroup.NewBankTypeClient(t.svcCtx.UserGroupCli.Conn())
	for {
		resp, err := cli.ListMemberIdsByBankIds(ctx, &userGroup.ListMemberIdsByBankIdsRequest{
			CompanyId: companyId,
			BankIds:   bankIDs,
			Pagination: &userGroup.Pagination{
				Page:     page,
				PageSize: pageSize,
			},
		})
		if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
			code := int32(0)
			if resp != nil && resp.GetBaseResp() != nil {
				code = resp.GetBaseResp().GetCode()
			}
			logx.WithContext(ctx).Errorf("bulkRewards ListMemberIdsByBankIds page=%d err=%v code=%v", page, err, code)
			return
		}
		ids := resp.GetUserIds()
		if len(ids) == 0 {
			return
		}
		for _, uid := range ids {
			if uid > 0 {
				fn(uid)
			}
		}
		if int64(len(ids)) < pageSize {
			return
		}
		page++
	}
}

func (t *bulkRewardsPromotionTask) iterateMembersByVipLevelIDs(ctx context.Context, companyId int64, vipLevelIDs []int64, fn func(userId, currentLevelID int64)) {
	if companyId <= 0 || len(vipLevelIDs) == 0 {
		return
	}
	const pageSize int64 = 500
	page := int64(1)
	cli := userGroup.NewMemberVipClient(t.svcCtx.UserGroupCli.Conn())
	for {
		resp, err := cli.ListMemberByVipLevelIDs(ctx, &userGroup.ListMemberByVipLevelIDsRequest{
			CompanyId:   companyId,
			VipLevelIds: vipLevelIDs,
			Pagination: &userGroup.Pagination{
				Page:     page,
				PageSize: pageSize,
			},
		})
		code := int32(0)
		if resp != nil && resp.GetBaseResp() != nil {
			code = resp.GetBaseResp().GetCode()
		}
		if err != nil || resp == nil || resp.GetBaseResp() == nil || code != svcErr.Success {
			logx.WithContext(ctx).Errorf("bulkRewards ListMemberByVipLevelIDs page=%d err=%v code=%v", page, err, code)
			return
		}
		members := resp.GetVipMembers()
		if len(members) == 0 {
			return
		}
		for _, vm := range members {
			if vm == nil || vm.UserId <= 0 {
				continue
			}
			fn(vm.UserId, vm.CurrentLevelId)
		}
		if int64(len(members)) < pageSize {
			return
		}
		page++
	}
}
