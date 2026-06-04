package subscriber

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/msgCenter"
	"git.168tzi.com/cash/common/protocol/system"
	"git.168tzi.com/cash/common/protocol/userGroup"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/internal/logic"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/workflows"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"git.168tzi.com/cash/common/plugin/mq/broker"
	"git.168tzi.com/cash/common/trace"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	promotionpb "git.168tzi.com/cash/promotion/types/promotion"
	promutils "git.168tzi.com/cash/promotion/utils"
	"github.com/zeromicro/go-zero/core/logx"
)

const bulkRewardsDisbursementLockPrefix = "cash:promotion:bulkRewards:disbursement:"

func (p *MQSubHandler) BulkRewardsDisbursementHandler(event broker.Event) (err error) {
	ctx := trace.RecreateTraceContext(context.Background(), trace.Params{})

	defer func() {
		_ = event.Ack()
	}()

	msg, ok := parseBulkRewardsDisbursementMsg(ctx, event)
	if !ok {
		return nil
	}

	lock, err := promutils.CommonLock(p, ctx, bulkRewardsDisbursementLockPrefix+strconv.FormatInt(msg.UserId, 10))
	if err != nil {
		logx.WithContext(ctx).Infof("bulkRewards lock skip userId=%d: %v", msg.UserId, err)
		return nil
	}
	defer promutils.Unlock(ctx, lock)

	rows, err := p.listDueBulkRewardsConfigs(ctx, msg.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards ListWithPromotion err: %v", err)
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	companyOtherInfo, err := LoadCompanyOtherInfo(ctx, p.svcCtx, msg.CompanyId)
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards GetCompanyOtherInfo companyId=%d err: %v", msg.CompanyId, err)
		return nil
	}

	claim := BuildBulkRewardsUserClaim(ctx, p.svcCtx, msg.UserId, msg.CompanyId)
	userSubs, err := BatchUserPromotionSubscripts(ctx, p.svcCtx, msg.UserId, PecifiedPromotionIDs(rows))
	if err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards batch subscripts userId=%d err: %v", msg.UserId, err)
		return err
	}

	for i := range rows {
		if err := GrantBulkRewardForUser(ctx, p.svcCtx, &rows[i], msg.UserId, companyOtherInfo, claim, userSubs); err != nil {
			logx.WithContext(ctx).Errorf("bulkRewards grant userId=%d promotionId=%d err: %v", msg.UserId, rows[i].PromotionId, err)
		}
	}
	return nil
}

func parseBulkRewardsDisbursementMsg(ctx context.Context, event broker.Event) (mqMsg.BulkRewardsDisbursementSync, bool) {
	var msg mqMsg.BulkRewardsDisbursementSync
	if len(event.Message().Body) == 0 {
		return msg, false
	}
	if err := json.Unmarshal(event.Message().Body, &msg); err != nil {
		logx.WithContext(ctx).Errorf("bulkRewards json parse err: %v", err)
		return msg, false
	}
	if msg.UserId <= 0 || msg.CompanyId <= 0 {
		return msg, false
	}
	logx.WithContext(ctx).Infof("bulkRewards disbursement userId=%d companyId=%d", msg.UserId, msg.CompanyId)
	return msg, true
}

func (p *MQSubHandler) listDueBulkRewardsConfigs(ctx context.Context, companyId int64) ([]model.EBulkRewardsConfig, error) {
	now := time.Now().UnixMilli()
	return p.svcCtx.Dao.EBulkRewardsConfigDao().ListWithPromotion(ctx,
		db.EBulkRewardsJoinPromotionScope(),
		db.PromotionEventOverlapWindowScope(now, now),
		db.EBulkRewardsScheduledDispatchScope(int32(promotionpb.BulkRewardsCollectionMode_Online)),
		db.EBulkRewardsCompanyScope(companyId),
	)
}

// LoadCompanyOtherInfo 查询公司订单前缀与时区（发放流水 NewUniqueKey 依赖）
func LoadCompanyOtherInfo(ctx context.Context, svcCtx *svc.ServiceContext, companyId int64) (*system.CompanyOtherInfo, error) {
	resp, err := system.NewSystemClient(svcCtx.SystemCli.Conn()).GetCompanyOtherInfo(ctx, &system.GetCompanyOtherInfoRequest{
		UserId: companyId,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.BaseResp == nil || resp.BaseResp.Code != svcErr.Success {
		code := int32(0)
		if resp != nil && resp.BaseResp != nil {
			code = resp.BaseResp.Code
		}
		return nil, fmt.Errorf("GetCompanyOtherInfo code=%v", code)
	}
	return resp.CompanyOtherInfo, nil
}

type LevelAndBankType struct {
	BankTypeID  int64
	BankTypeStr string
	VipID       int64
	VipLevel    int
}

func BuildBulkRewardsUserClaim(ctx context.Context, svcCtx *svc.ServiceContext, userId, companyId int64) LevelAndBankType {
	bankTypeStr, bankTypeID, err := GetMemberBankTypeClaim(ctx, svcCtx, userId, companyId)
	if err != nil {
		logx.WithContext(ctx).Infof("bulkRewards GetMemberBankTypeClaim userId=%d err=%v", userId, err)
	}
	vipLevel, vipID := GetMemberVipClaim(ctx, svcCtx, userId)
	return LevelAndBankType{
		BankTypeID:  bankTypeID,
		BankTypeStr: bankTypeStr,
		VipID:       vipID,
		VipLevel:    vipLevel,
	}
}

func GetMemberBankTypeClaim(ctx context.Context, svcCtx *svc.ServiceContext, userId, companyId int64) (currentType string, configID int64, err error) {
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

func GetMemberVipClaim(ctx context.Context, svcCtx *svc.ServiceContext, userId int64) (vip int, vipID int64) {
	resp, err := userGroup.NewMemberVipClient(svcCtx.UserGroupCli.Conn()).GetMemberVip(ctx, &userGroup.GetMemberVipRequest{UserId: userId})
	if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		return vip, 0
	}
	if vm := resp.GetVipMember(); vm != nil {
		vipID = vm.GetCurrentLevelId()
		if vipID != 0 {
			vip = int(vipID)
		}
	}
	return vip, vipID
}

func BatchUserPromotionSubscripts(ctx context.Context, svcCtx *svc.ServiceContext, userId int64, promotionIds []int64) (map[int64]int32, error) {
	if userId <= 0 || len(promotionIds) == 0 {
		return nil, nil
	}
	numbers, err := svcCtx.Dao.EBulkRewardsConfigNumbersDao().ListByPromotionId(ctx, promotionIds, db.EBulkRewardsNumbersUserScope(userId))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int32, len(numbers))
	for i := range numbers {
		out[numbers[i].PromotionId] = numbers[i].Subscript
	}
	return out, nil
}

// PecifiedPromotionIDs 从任务列表中提取需查指定名单的 promotionId
func PecifiedPromotionIDs(rows []model.EBulkRewardsConfig) []int64 {
	var ids []int64
	for i := range rows {
		if rows[i].DistributionGroup == promotionpb.BulkRewardsDistributionGroup_Pecified {
			ids = append(ids, rows[i].PromotionId)
		}
	}
	return ids
}

// GrantBulkRewardForUser 为 BatchUserPromotionSubscripts 结果，可避免指定人群 N 次 DB 查询。
func GrantBulkRewardForUser(ctx context.Context, svcCtx *svc.ServiceContext, row *model.EBulkRewardsConfig, userId int64, companyOtherInfo *system.CompanyOtherInfo, claim LevelAndBankType, userSubs map[int64]int32) error {
	awards := row.Award.Data()
	if len(awards) == 0 {
		return nil
	}
	idx := BuildBulkRewardsAwardIndex(awards)

	switch row.DistributionGroup {
	case promotionpb.BulkRewardsDistributionGroup_Pecified:
		sub, ok := userSubs[row.PromotionId]
		if !ok {
			n, err := svcCtx.Dao.EBulkRewardsConfigNumbersDao().GetByPromotionAndUser(ctx, row.PromotionId, userId)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			sub = n.Subscript
		}
		awardIdx := int(sub)
		if awardIdx < 0 || awardIdx >= len(awards) {
			awardIdx = 0
		}
		return GrantIfEligible(svcCtx, ctx, row, userId, &awards[awardIdx], companyOtherInfo, claim)

	case promotionpb.BulkRewardsDistributionGroup_All:
		ac := idx.AwardForVip(claim.VipID)
		if ac == nil {
			return nil
		}
		return GrantIfEligible(svcCtx, ctx, row, userId, ac, companyOtherInfo, claim)

	case promotionpb.BulkRewardsDistributionGroup_MemberBankType:
		ac := idx.AwardForBank(claim.BankTypeID)
		if ac == nil {
			return nil
		}
		return GrantIfEligible(svcCtx, ctx, row, userId, ac, companyOtherInfo, claim)

	default:
		return nil
	}
}

// BulkRewardsAwardIndex VIP / 银行类型 -> 奖励档位 O(1) 索引
type BulkRewardsAwardIndex struct {
	byVip  map[int64]*model.AwardConfig
	byBank map[int64]*model.AwardConfig
}

func BuildBulkRewardsAwardIndex(awards []model.AwardConfig) BulkRewardsAwardIndex {
	byVip := make(map[int64]*model.AwardConfig)
	byBank := make(map[int64]*model.AwardConfig)
	for i := range awards {
		for _, v := range awards[i].VipList {
			id := int64(v)
			if id > 0 && byVip[id] == nil {
				byVip[id] = &awards[i]
			}
		}
		for _, b := range awards[i].BankTypeListId {
			if b > 0 && byBank[b] == nil {
				byBank[b] = &awards[i]
			}
		}
	}
	return BulkRewardsAwardIndex{byVip: byVip, byBank: byBank}
}

func (idx BulkRewardsAwardIndex) AwardForVip(vipID int64) *model.AwardConfig {
	return idx.byVip[vipID]
}

func (idx BulkRewardsAwardIndex) AwardForBank(bankTypeID int64) *model.AwardConfig {
	return idx.byBank[bankTypeID]
}

func (idx BulkRewardsAwardIndex) DistinctVipLevelIDs() []int64 {
	out := make([]int64, 0, len(idx.byVip))
	for id := range idx.byVip {
		out = append(out, id)
	}
	return out
}

func (idx BulkRewardsAwardIndex) DistinctBankIDs() []int64 {
	out := make([]int64, 0, len(idx.byBank))
	for id := range idx.byBank {
		out = append(out, id)
	}
	return out
}

func GrantIfEligible(svcCtx *svc.ServiceContext, ctx context.Context, row *model.EBulkRewardsConfig, userId int64, award *model.AwardConfig, companyOtherInfo *system.CompanyOtherInfo, claim LevelAndBankType) error {
	if userId <= 0 || award == nil {
		return nil
	}
	_, err := svcCtx.Dao.PromotionTransactionDao().GetByModel(ctx, model.PromotionTransaction{
		PromotionId: row.PromotionId,
		UserId:      userId,
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	logx.WithContext(ctx).Infof("GrantIfEligible %v %v %v %v", row, award, companyOtherInfo, userId)
	uResp, err := users.NewUsersClient(svcCtx.UsersCli.Conn()).GetUserInfoByUserId(ctx, &users.GetUserInfoByUserIdRequest{UserId: userId})
	if err != nil || uResp.GetBaseResp() == nil || uResp.GetBaseResp().GetCode() != svcErr.Success || uResp.User == nil {
		return fmt.Errorf("GetUserInfoByUserId err=%v", err)
	}
	u := uResp.User
	if u.CompanyId != row.CompanyId || u.Status != users.UserStatus_UserStatusEnabled {
		return nil
	}

	amount, err := resolveAwardAmount(row, award)
	if err != nil || amount.IsZero() {
		return err
	}
	requireFlow := amount.Mul(award.FlowRate)

	tid := fmt.Sprintf("bulk-scheduled-p%d-u%d", row.PromotionId, userId)
	txn := &model.PromotionTransaction{
		TransactionId:       tid,
		PromotionId:         row.PromotionId,
		ConditionId:         userId,
		ConditionCurrencyId: 0,
		UserId:              userId,
		Amount:              amount,
		Currency:            row.Currency,
		Key:                 row.Promotion.Key,
		Source:              promEnum.PromotionAwardSourceBulkRewards,
		CompanyId:           row.CompanyId,
		Extra: datatypes.NewJSONType(model.PromotionTransactionExtra{
			EBulkRewardsConfigSnapshot: bulkRewardsEBulkConfigSnapshot(row),
			EBulkRewardsAwardConfigNumber: &model.EBulkRewardsAwardConfigNumber{
				Vip:        claim.VipLevel,
				Amount:     amount,
				FlowRate:   award.FlowRate,
				BankType:   claim.BankTypeStr,
				VipId:      claim.VipID,
				BankTypeId: claim.BankTypeID,
			},
		}),
	}
	txn.NewUniqueKey = txn.GetNewUniqueKeyWithPrefix(companyOtherInfo.OrderPrefix, companyOtherInfo.Timezone)
	grantReq := buildBulkGrantPromotionRequest(txn, &row.Promotion, amount, requireFlow, row.Currency, userId, row.CompanyId)

	var granted bool
	err = svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			if e := svcCtx.Dao.PromotionTransactionDao().Create(ctx, txn); e != nil {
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
		logic.PromotionTransactionSync(ctx, svcCtx, *txn, svcCtx.Kafka)
		if row.SiteMessageSwitch == promEnum.SiteMessageSwitchOn {
			_, err = msgCenter.NewMsgCenterClient(svcCtx.MsgCenterCli.Conn()).CreateInnerMail(ctx, &msgCenter.CreateInnerMailRequest{
				Title:     row.Promotion.Title,
				Content:   row.SiteMessage,
				SenderId:  companyOtherInfo.UserId,
				CompanyId: companyOtherInfo.UserId,
				Receiver: []*msgCenter.Receiver{
					{
						Id:       userId,
						Account:  uResp.User.Account,
						Nickname: uResp.User.NickName,
					},
				},
			})
			if err != nil {
				logx.WithContext(ctx).Errorf("CreateInnerMail RPC error:err(%+v)", err)
			}
		}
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

func bulkRewardsEBulkConfigSnapshot(src *model.EBulkRewardsConfig) *model.EBulkRewardsConfig {
	if src == nil {
		return &model.EBulkRewardsConfig{}
	}
	src.Numbers = []model.EBulkRewardsConfigNumbers{}
	return src
}

func buildBulkGrantPromotionRequest(txn *model.PromotionTransaction, prom *model.Promotion, amount, requireFlow decimal.Decimal, currency string, userId, companyId int64) *cashFlow.GrantPromotionRequest {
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
				GameTypeList:               []*cashFlow.GameType{},
				MergeDeposit:               false,
				CashExtraRequireAmountFlow: decimal.Zero.String(),
				TransactionId:              txn.NewUniqueKey,
			},
		},
	}
}
