package logic

import (
	"context"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPromotionRewardListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPromotionRewardListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPromotionRewardListLogic {
	return &GetPromotionRewardListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPromotionRewardListLogic) GetPromotionRewardList(in *promotion.GetPromotionRewardListRequest) (*promotion.GetPromotionRewardListResponse, error) {
	res := &promotion.GetPromotionRewardListResponse{BaseResp: successResp()}
	scopes := make([]db.Scopef, 0)
	if len(in.UserIds) != 0 {
		scopes = append(scopes, db.UserIdsInScope(in.UserIds))
	}
	if len(in.TransactionId) != 0 {
		scopes = append(scopes, db.Where("transaction_id", in.TransactionId))
	}
	if len(in.Currency) != 0 {
		scopes = append(scopes, db.Where("currency IN (?)", in.Currency))
	}
	if in.PromotionId != 0 {
		scopes = append(scopes, db.Where("promotion_id", in.PromotionId))
	}
	if len(in.PromotionTitle) != 0 {
		scopes = append(scopes, db.Where("promotion_title LIKE (?)", in.PromotionTitle+"%"))
	}
	if in.Key != 0 {
		scopes = append(scopes, db.Where("key", in.Key))
	}
	var filterKey string
	switch in.FilterTimeType {
	case promotion.FilterTimeType_FilterTimeTypeCreate:
		filterKey = "create_time"
	case promotion.FilterTimeType_FilterTimeTypeWaitCollect:
		filterKey = "wait_collect_time"
	case promotion.FilterTimeType_FilterTimeTypeCollected:
		filterKey = "collected_time"
	case promotion.FilterTimeType_FilterTimeTypeProcess:
		filterKey = "process_time"
	case promotion.FilterTimeType_FilterTimeTypeExpired:
		filterKey = "expire_time"
	case promotion.FilterTimeType_FilterTimeTypeUnknown:
	}
	if len(filterKey) != 0 {
		if in.StartTime != 0 {
			scopes = append(scopes, db.Where(filterKey+" >= ?", in.StartTime))
		}
		if in.EndTime != 0 {
			scopes = append(scopes, db.Where(filterKey+" <= ?", in.EndTime))
		}
	}
	if in.AwardStatus != promotion.SignInAwardStatus_SignInAwardStatusUnknown {
		scopes = append(scopes, db.Where("award_status", in.AwardStatus))
	}
	if len(in.Remark) != 0 {
		scopes = append(scopes, db.Where("remark LIKE (?)", in.Remark+"%"))
	}
	if len(in.CreatorIds) != 0 {
		scopes = append(scopes, db.Where("creator_id IN (?)", in.CreatorIds))
	}
	if len(in.UpdaterIds) != 0 {
		scopes = append(scopes, db.Where("updater_id IN (?)", in.UpdaterIds))
	}

	in.Pagination = paginationCheck(in.Pagination)
	rewards, total, err := l.svcCtx.Dao.SignInRewardDao().Page(l.ctx, int(in.Pagination.PageSize), int(in.Pagination.Page), in.BankType, scopes...)
	if err != nil {
		return nil, err
	}

	in.Pagination.Total = total
	res.Pagination = in.Pagination
	res.Rewards = dto.SignInPromotionRewardsDto(rewards)

	return res, nil
}
