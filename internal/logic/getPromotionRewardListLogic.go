package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"time"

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
	// 查找已存在的reward如果已超出待领取时间，则更新为已失效
	err := l.svcCtx.Dao.SignInRewardDao().UpdateColumn(l.ctx, "award_status", promotion.SignInAwardStatus_SignInAwardStatusExpired, db.Where("expire_time <= ?", time.Now().UnixMilli()), db.Where("expire_time != ?", 0), db.Where("award_status != ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	if err != nil {
		logx.WithContext(l.ctx).Errorf("GetPromotionRewardList SignInRewardDao().UpdateColumn error: %v", err)
	}

	res := &promotion.GetPromotionRewardListResponse{BaseResp: successResp()}
	scopes := make([]db.Scopef, 0)
	if len(in.UserIds) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "user_id IN ?", in.UserIds))
	}
	if len(in.TransactionId) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "transaction_id", in.TransactionId))
	}
	if len(in.Currency) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "currency IN (?)", in.Currency))
	}
	if in.PromotionId != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "promotion_id", in.PromotionId))
	}
	if len(in.PromotionTitle) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "promotion_title LIKE (?)", "%"+in.PromotionTitle+"%"))
	}
	if in.Key != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "key", in.Key))
	}
	if in.CompanyId != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "company_id", in.CompanyId))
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
			scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, filterKey+" >= ?", in.StartTime))
		}
		if in.EndTime != 0 {
			scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, filterKey+" <= ?", in.EndTime))
		}
	}
	if in.AwardStatus != promotion.SignInAwardStatus_SignInAwardStatusUnknown {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "award_status", in.AwardStatus))
	}
	if len(in.Remark) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "remark LIKE (?)", in.Remark+"%"))
	}
	if len(in.CreatorIds) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "creator_id IN (?)", in.CreatorIds))
	}
	if len(in.UpdaterIds) != 0 {
		scopes = append(scopes, db.JoinWhere(model.TableNameUserSignInReward, "updater_id IN (?)", in.UpdaterIds))
	}

	in.Pagination = paginationCheck(in.Pagination)
	rewards, total, err := l.svcCtx.Dao.SignInRewardDao().Page(l.ctx, int(in.Pagination.PageSize), int(in.Pagination.Page), in.BankType, scopes...)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	promIdSet := make(map[int64]struct{})
	for _, reward := range rewards {
		promIdSet[reward.PromotionID] = struct{}{}
	}
	promIds := utils.SetToSlice(promIdSet)
	promIdToProm := make(map[int64]*model.Promotion)
	if len(promIds) != 0 {
		promotions, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.Where("id IN (?)", promIds), db.UnScoped())
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
		for _, prom := range promotions {
			promIdToProm[prom.Id] = &prom
		}
	}

	in.Pagination.Total = total
	res.Pagination = in.Pagination
	res.Rewards = dto.SignInPromotionRewardsDto(rewards)
	for _, reward := range res.Rewards {
		prom, ok := promIdToProm[reward.PromotionId]
		if !ok {
			continue
		}
		if content, ok := prom.Extra.Data().Contents[in.Language]; ok {
			reward.PromotionTitle = content.Title
		}
	}

	return res, nil
}
