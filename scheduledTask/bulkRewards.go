package scheduledTask

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"git.168tzi.com/cash/common/protocol/system"
	"math/big"
	"strings"
	"time"

	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/userGroup"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	promotionpb "git.168tzi.com/cash/promotion/types/promotion"
	promutils "git.168tzi.com/cash/promotion/utils"
	"git.168tzi.com/cash/promotion/workflows"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/datatypes"
	"gorm.io/gorm"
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
	scopes := []db.Scopef{
		db.EBulkRewardsJoinPromotionScope(),
		db.PromotionEventOverlapWindowScope(now, now),
		db.EBulkRewardsScheduledDispatchScope(now),
	}
	rows, _, err := t.svcCtx.Dao.EBulkRewardsConfigDao().ListWithPromotionAndNumbers(ctx, scopes...)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards ListWithPromotionAndNumbers err: %v", err)
		return
	}
	if len(rows) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards task: no scheduled bulk reward promotions in window")
		return
	}
	logx.WithContext(ctx).Infof("bulkRewards task: processing %d promotion(s)", len(rows))
	for i := range rows {
		row := &rows[i]
		companyOtherInfo, errs := system.NewSystemClient(t.svcCtx.SystemCli.Conn()).GetCompanyOtherInfo(ctx, &system.GetCompanyOtherInfoRequest{UserId: row.CompanyId})
		if errs != nil {
			logx.WithContext(ctx).Errorf("GetCompanyOtherInfo err(%+v)", errs)
			continue
		}
		if companyOtherInfo.BaseResp.Code != svcErr.Success {
			logx.WithContext(ctx).Errorf("GetCompanyOtherInfo err(%+v)", companyOtherInfo.BaseResp)
			continue
		}
		t.processConfig(ctx, row, companyOtherInfo.CompanyOtherInfo)
	}
}

func (t *bulkRewardsPromotionTask) processConfig(ctx context.Context, row *model.EBulkRewardsConfig, companyOtherInfo *system.CompanyOtherInfo) {
	prom := &row.Promotion
	awards := row.Award.Data()
	if len(awards) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d: empty award", row.PromotionId)
		return
	}
	switch row.DistributionGroup {
	case promotionpb.BulkRewardsDistributionGroup_Pecified:
		t.dispatchSpecified(ctx, row, prom, awards, companyOtherInfo)
	case promotionpb.BulkRewardsDistributionGroup_All:
		t.dispatchAllMembers(ctx, row, prom, awards, companyOtherInfo)
	case promotionpb.BulkRewardsDistributionGroup_MemberBankType:
		t.dispatchMemberBankType(ctx, row, prom, awards, companyOtherInfo)
	default:
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d: unknown distribution group %v", row.PromotionId, row.DistributionGroup)
	}
}

func (t *bulkRewardsPromotionTask) dispatchSpecified(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, awards []model.AwardConfig, companyOtherInfo *system.CompanyOtherInfo) {
	for _, n := range row.Numbers {
		if n.UserId <= 0 {
			continue
		}
		idx := int(n.Subscript)
		if idx < 0 || idx >= len(awards) {
			idx = 0
		}
		if err := t.grantIfEligible(ctx, row, prom, n.UserId, idx, &awards[idx], companyOtherInfo); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", n.UserId, row.PromotionId, err)
		}
	}
}

func (t *bulkRewardsPromotionTask) dispatchAllMembers(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, awards []model.AwardConfig, companyOtherInfo *system.CompanyOtherInfo) {
	vipLevelIDs := distinctVipLevelIDsFromAwards(awards)
	if len(vipLevelIDs) == 0 {
		logx.WithContext(ctx).Infof("bulkRewards skip promotionId=%d distribution=all: no vip levels in award config", row.PromotionId)
		return
	}
	t.iterateMembersByVipLevelIDs(ctx, row.CompanyId, vipLevelIDs, func(userId, currentLevelID int64) {
		idx, ac := pickAwardByVipLevelID(awards, currentLevelID)
		if ac == nil {
			return
		}
		if err := t.grantIfEligible(ctx, row, prom, userId, idx, ac, companyOtherInfo); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", userId, row.PromotionId, err)
		}
	})
}

func (t *bulkRewardsPromotionTask) dispatchMemberBankType(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, awards []model.AwardConfig, companyOtherInfo *system.CompanyOtherInfo) {
	tryGrant := func(userId int64) {
		bankTypes, bankTypeID, err := getUserBankTypes(ctx, t.svcCtx, userId, row.CompanyId)
		if err != nil || len(bankTypes) == 0 {
			return
		}
		idx, ac := pickAwardByBank(awards, bankTypeID)
		if ac == nil {
			return
		}
		if err := t.grantIfEligible(ctx, row, prom, userId, idx, ac, companyOtherInfo); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", userId, row.PromotionId, err)
		}
	}
	bankIDs := distinctBankIDsFromAwards(awards)
	if len(bankIDs) > 0 {
		t.iterateMemberIDsByBankIDs(ctx, row.CompanyId, bankIDs, tryGrant)
		return
	}
}

// distinctBankIDsFromAwards 汇总各档奖励里配置的会员银行类型配置 id（与 ListMemberIdsByBankIds 的 bank_ids 一致）
func distinctBankIDsFromAwards(awards []model.AwardConfig) []int64 {
	seen := make(map[int64]struct{})
	var out []int64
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

// iterateMemberIDsByBankIDs 按银行类型配置 id 分页拉取会员 userId（BankType.ListMemberIdsByBankIds）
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
			logx.WithContext(ctx).Errorf("bulkRewards ListMemberIdsByBankIds page=%d err=%v code=%v", page, err, resp.GetBaseResp().GetCode())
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

// distinctVipLevelIDsFromAwards 汇总各档奖励里配置的 VIP 等级 ID（与 userGroup 侧 current_level_id 一致）
func distinctVipLevelIDsFromAwards(awards []model.AwardConfig) []int64 {
	seen := make(map[int64]struct{})
	var out []int64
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

func pickAwardByVipLevelID(awards []model.AwardConfig, currentLevelID int64) (int, *model.AwardConfig) {
	for i := range awards {
		for _, v := range awards[i].VipList {
			if int64(v) == currentLevelID {
				return i, &awards[i]
			}
		}
	}
	return -1, nil
}

// iterateMembersByVipLevelIDs 按 VIP 等级分页拉取会员（MemberVip.ListMemberByVipLevelIDs）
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

// iterateCompanyMemberUserIds 无 VIP 档位配置时的兜底：按公司分页拉会员 ID
func (t *bulkRewardsPromotionTask) iterateCompanyMemberUserIds(ctx context.Context, companyId int64, fn func(userId int64)) {
	if companyId <= 0 {
		return
	}
	const pageSize int64 = 500
	page := int64(1)
	cli := users.NewUsersClient(t.svcCtx.UsersCli.Conn())
	for {
		resp, err := cli.ListUserIdsByCompany(ctx, &users.ListUserIdsByCompanyRequest{
			CompanyId: []int64{companyId},
			UserType:  users.UserType_UserTypeMember,
			Pagination: &users.Pagination{
				Page:     page,
				PageSize: pageSize,
			},
		})
		if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
			code := int32(0)
			if resp != nil && resp.GetBaseResp() != nil {
				code = resp.GetBaseResp().GetCode()
			}
			logx.WithContext(ctx).Errorf("bulkRewards ListUserIdsByCompany page=%d err=%v code=%v", page, err, code)
			return
		}
		ids := resp.GetUserIds()
		if len(ids) == 0 {
			return
		}
		for _, uid := range ids {
			fn(uid)
		}
		if int64(len(ids)) < pageSize {
			return
		}
		page++
	}
}

func pickAwardByBank(awards []model.AwardConfig, bankTypeID int64) (int, *model.AwardConfig) {
	set := utils.UniqueSet([]int64{bankTypeID})
	for i := range awards {
		for _, b := range awards[i].BankTypeListId {
			if _, ok := set[b]; ok {
				return i, &awards[i]
			}
		}
	}
	return -1, nil
}

func getUserBankTypes(ctx context.Context, svcCtx *svc.ServiceContext, userId, companyId int64) (string, int64, error) {
	currentType, bankTypeID, err := getMemberBankTypeClaim(ctx, svcCtx, userId, companyId)
	if err != nil || currentType == "" {
		if err != nil {
			return "", 0, err
		}
		return "", 0, nil
	}
	return currentType, bankTypeID, nil
}

// getMemberBankTypeClaim 领取时的会员银行类型编码及配置主键 id（WithConfig）
func getMemberBankTypeClaim(ctx context.Context, svcCtx *svc.ServiceContext, userId, companyId int64) (currentType string, configID int64, err error) {
	resp, err := userGroup.NewBankTypeClient(svcCtx.UserGroupCli.Conn()).GetMemberBankType(ctx, &userGroup.GetMemberBankTypeRequest{
		CompanyId:  companyId,
		UserId:     userId,
		WithConfig: true,
	})
	if err != nil {
		return "", 0, err
	}
	if resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		code := int32(0)
		if resp != nil && resp.GetBaseResp() != nil {
			code = resp.GetBaseResp().GetCode()
		}
		return "", 0, fmt.Errorf("GetMemberBankType code=%v", code)
	}
	mbc := resp.GetMemberBankType()
	if mbc == nil || mbc.MemberBankType == nil {
		return "", 0, nil
	}
	currentType = strings.TrimSpace(mbc.MemberBankType.GetCurrentType())
	if mbc.CurrentConfig != nil {
		configID = mbc.CurrentConfig.GetId()
	}
	if configID == 0 {
		configID = mbc.MemberBankType.GetCurrentConfigId()
	}
	return currentType, configID, nil
}

// getMemberVipClaim 领取时的 VIP 等级（Handicap）与 VIP 等级 id（MemberVip.CurrentLevelId）
func getMemberVipClaim(ctx context.Context, svcCtx *svc.ServiceContext, userId int64, uResp *users.GetUserInfoByUserIdResponse) (vip int, vipID int64) {
	if uResp != nil && uResp.MemberExtra != nil {
		vip = int(uResp.MemberExtra.GetHandicap())
	}
	resp, err := userGroup.NewMemberVipClient(svcCtx.UserGroupCli.Conn()).GetMemberVip(ctx, &userGroup.GetMemberVipRequest{UserId: userId})
	if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		return vip, 0
	}
	if vm := resp.GetVipMember(); vm != nil {
		vipID = vm.GetCurrentLevelId()
		if vip == 0 && vipID != 0 {
			vip = int(vipID)
		}
	}
	return vip, vipID
}

func bulkRewardsEBulkConfigSnapshot(src *model.EBulkRewardsConfig) *model.EBulkRewardsConfig {
	if src == nil {
		return &model.EBulkRewardsConfig{}
	}
	out := src
	out.Promotion = model.Promotion{
		EventStart: src.Promotion.EventStart,
		EventEnd:   src.Promotion.EventEnd,
		Id:         src.Promotion.Id,
		CompanyId:  src.Promotion.CompanyId,
	}
	out.Numbers = []model.EBulkRewardsConfigNumbers{}
	return out
}

func (t *bulkRewardsPromotionTask) grantIfEligible(ctx context.Context, row *model.EBulkRewardsConfig, prom *model.Promotion, userId int64, awardIdx int, award *model.AwardConfig, companyOtherInfo *system.CompanyOtherInfo) error {
	if userId <= 0 || award == nil {
		return nil
	}
	_ = awardIdx
	uResp, err := users.NewUsersClient(t.svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || uResp.GetBaseResp() == nil || uResp.GetBaseResp().GetCode() != svcErr.Success || uResp.User == nil {
		return fmt.Errorf("GetUserInfoByUserId err=%v", err)
	}
	u := uResp.User
	if u.CompanyId != row.CompanyId {
		return nil
	}
	if u.Status != users.UserStatus_UserStatusEnabled {
		return nil
	}

	amount, err := resolveAwardAmount(row, award)
	if err != nil || amount.IsZero() {
		return err
	}
	requireFlow := amount.Mul(award.FlowRate)
	_, err = t.svcCtx.Dao.PromotionTransactionDao().GetByModel(ctx, model.PromotionTransaction{
		PromotionId: row.PromotionId,
		UserId:      userId,
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	bankTypeStr, bankTypeID, err := getMemberBankTypeClaim(ctx, t.svcCtx, userId, row.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Infof("getMemberBankTypeClaim err=%v userId=%v", err, userId)
	}
	vipLevel, vipID := getMemberVipClaim(ctx, t.svcCtx, userId, uResp)

	tid := fmt.Sprintf("bulk-scheduled-p%d-u%d", row.PromotionId, userId)
	txn := &model.PromotionTransaction{
		TransactionId:       tid,
		PromotionId:         row.PromotionId,
		ConditionId:         userId,
		ConditionCurrencyId: 0,
		UserId:              userId,
		Amount:              amount,
		Currency:            row.Currency,
		Key:                 prom.Key,
		Source:              promEnum.PromotionAwardSourceBulkRewards,
		CompanyId:           row.CompanyId,
		Extra: datatypes.NewJSONType(model.PromotionTransactionExtra{
			EBulkRewardsConfigSnapshot: bulkRewardsEBulkConfigSnapshot(row),
			EBulkRewardsAwardConfigNumber: &model.EBulkRewardsAwardConfigNumber{
				Vip:        vipLevel,
				Amount:     amount,
				FlowRate:   award.FlowRate,
				BankType:   bankTypeStr,
				VipId:      vipID,
				BankTypeId: bankTypeID,
			},
		}),
	}
	txn.NewUniqueKey = txn.GetNewUniqueKeyWithPrefix(companyOtherInfo.OrderPrefix, companyOtherInfo.Timezone)
	grantReq := buildBulkGrantPromotionRequest(txn, prom, amount, requireFlow, row.Currency, userId, row.CompanyId)

	var granted bool
	err = t.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			if e := t.svcCtx.Dao.PromotionTransactionDao().Create(ctx, txn); e != nil {
				if utils.IsDuplicateKeyError(e) {
					return nil
				}
				return e
			}
			var e error
			_, e = workflows.GrantPromotionBonusActivity(ctx, grantReq)
			if e != nil {
				return e
			}
			granted = true
			return nil
		},
	})
	if err != nil {
		return err
	}
	if granted {
		logic.PromotionTransactionSync(ctx, t.svcCtx, *txn, t.svcCtx.Kafka)
	}
	return nil
}

func resolveAwardAmount(row *model.EBulkRewardsConfig, award *model.AwardConfig) (decimal.Decimal, error) {
	switch row.DistributionMode {
	case promotionpb.BulkRewardsDistributionMode_Fixed:
		return award.FixedAmount, nil
	case promotionpb.BulkRewardsDistributionMode_Random:
		return randomAmountBetween(award.MinRandomAmount, award.MaxRandomAmount)
	default:
		return award.FixedAmount, nil
	}
}

func randomAmountBetween(minD, maxD decimal.Decimal) (decimal.Decimal, error) {
	span := maxD.Sub(minD)
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return decimal.Zero, err
	}
	r := decimal.NewFromInt(n.Int64()).Div(decimal.NewFromInt(1_000_000))
	return minD.Add(span.Mul(r)), nil
}

func buildBulkGrantPromotionRequest(txn *model.PromotionTransaction, prom *model.Promotion, amount, requireFlow decimal.Decimal, currency string, userId, companyId int64) *cashFlow.GrantPromotionRequest {
	gameTypes := make([]*cashFlow.GameType, 0, len(prom.GameTypeList))
	return &cashFlow.GrantPromotionRequest{
		UserId:    userId,
		Currency:  currency,
		CompanyId: companyId,
		PromotionList: []*cashFlow.PromotionInfo{
			{
				WalletType:                 workflows.MapPromotionModeToWalletType(prom.Mode),
				Amount:                     amount.String(),
				PromotionId:                prom.Id,
				RequireAmountFlow:          requireFlow.String(),
				GameTypeList:               gameTypes,
				MergeDeposit:               false,
				CashExtraRequireAmountFlow: decimal.Zero.String(),
				TransactionId:              txn.NewUniqueKey,
			},
		},
	}
}
