package logic

import (
	"context"
	"strconv"

	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type ListBulkRewardsPromotionTransactionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListBulkRewardsPromotionTransactionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBulkRewardsPromotionTransactionLogic {
	return &ListBulkRewardsPromotionTransactionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListBulkRewardsPromotionTransactionLogic) ListBulkRewardsPromotionTransaction(in *promotion.ListBulkRewardsPromotionTransactionRequest) (*promotion.ListBulkRewardsPromotionTransactionResponse, error) {
	logx.WithContext(l.ctx).Infof("ListBulkRewardsPromotionTransactionLogic.ListBulkRewardsPromotionTransaction")
	res := &promotion.ListBulkRewardsPromotionTransactionResponse{BaseResp: successResp()}
	if in == nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	if in.CompanyId <= 0 {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	in.Pagination = paginationCheck(in.Pagination)
	filterScopes := listBulkRewardsPromotionTransactionFilterScopes(in)

	total, err := l.svcCtx.Dao.PromotionTransactionDao().CountWithScope(l.ctx, filterScopes...)
	if err != nil {
		l.Errorf("ListBulkRewardsPromotionTransaction CountWithScope err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	in.Pagination.Total = total

	offset, limit := pageTo(in.Pagination)
	listScopes := append(append([]db.Scopef{}, filterScopes...), db.DescOrder("create_time"), db.PaginationScope(offset, limit))
	rows, err := l.svcCtx.Dao.PromotionTransactionDao().ListWithScope(l.ctx, listScopes...)
	if err != nil {
		l.Errorf("ListBulkRewardsPromotionTransaction ListWithScope err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	accountByUser := l.bulkRewardsTxnUserAccounts(rows)
	out := make([]*promotion.BulkRewardsPromotionTransaction, 0, len(rows))
	for i := range rows {
		out = append(out, bulkRewardsPromotionTransactionToProto(&rows[i], accountByUser[rows[i].UserId]))
	}
	res.List = out
	res.Pagination = in.Pagination
	return res, nil
}

func listBulkRewardsPromotionTransactionFilterScopes(in *promotion.ListBulkRewardsPromotionTransactionRequest) []db.Scopef {
	scopes := []db.Scopef{
		db.PromotionCompanyScope(in.CompanyId),
		db.PromotionSourceScope(promEnum.PromotionAwardSourceBulkRewards),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeBulkRewards)),
	}
	if len(in.PromotionId) > 0 {
		scopes = append(scopes, db.PromotionIdsInScope(in.PromotionId))
	}
	if in.StartTimeStamp > 0 && in.EndTimeStamp > 0 {
		scopes = append(scopes, db.CreateTimeBetweenScope(in.StartTimeStamp, in.EndTimeStamp))
	} else if in.StartTimeStamp > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("create_time >= ?", in.StartTimeStamp)
		})
	} else if in.EndTimeStamp > 0 {
		scopes = append(scopes, func(d *gorm.DB) *gorm.DB {
			return d.Where("create_time <= ?", in.EndTimeStamp)
		})
	}
	return scopes
}

func (l *ListBulkRewardsPromotionTransactionLogic) bulkRewardsTxnUserAccounts(rows []model.PromotionTransaction) map[int64]string {
	if len(rows) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(rows))
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		uid := rows[i].UserId
		if uid <= 0 {
			continue
		}
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		ids = append(ids, uid)
	}
	if len(ids) == 0 {
		return nil
	}
	resp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListUser(l.ctx, &users.ListUserRequest{UserId: ids})
	if err != nil || resp == nil || resp.GetBaseResp() == nil || resp.GetBaseResp().GetCode() != svcErr.Success {
		if err != nil {
			l.Errorf("ListBulkRewardsPromotionTransaction ListUser err: %v", err)
		}
		return nil
	}
	out := make(map[int64]string, len(resp.UserList))
	for _, u := range resp.UserList {
		if u == nil {
			continue
		}
		out[u.Id] = u.Account
	}
	return out
}

func bulkRewardsPromotionTransactionToProto(t *model.PromotionTransaction, account string) *promotion.BulkRewardsPromotionTransaction {
	var memberBankType, memberLevel string
	if extra := t.Extra.Data(); extra.EBulkRewardsAwardConfigNumber != nil {
		memberBankType = extra.EBulkRewardsAwardConfigNumber.BankType
		if extra.EBulkRewardsAwardConfigNumber.Vip > 0 {
			memberLevel = strconv.Itoa(extra.EBulkRewardsAwardConfigNumber.Vip)
		}
	}

	return &promotion.BulkRewardsPromotionTransaction{
		Id:                  t.Id,
		TransactionId:       t.TransactionId,
		PromotionId:         t.PromotionId,
		ConditionCurrencyId: t.ConditionCurrencyId,
		UserId:              t.UserId,
		Account:             account,
		Amount:              t.Amount.String(),
		Currency:            t.Currency,
		Key:                 t.Key,
		CompanyId:           t.CompanyId,
		NewUniqueKey:        t.NewUniqueKey,
		CreateTime:          t.CreateTime,
		MemberBankType:      memberBankType,
		MemberLevel:         memberLevel,
	}
}
