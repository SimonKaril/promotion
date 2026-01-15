package logic

import (
	"context"

	activity "git.168tzi.com/cash/common/protocol/bonus"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetActivityBaseInfoByTransactionIdsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetActivityBaseInfoByTransactionIdsLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetActivityBaseInfoByTransactionIdsLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetActivityBaseInfoByTransactionIdsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetActivityBaseInfoByTransactionIdsLogic {
	return &GetActivityBaseInfoByTransactionIdsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetActivityBaseInfoByTransactionIdsLogic) GetActivityBaseInfoByTransactionIds(in *promotion.GetActivityBaseInfoByTransactionIdsRequest) (*promotion.GetActivityBaseInfoByTransactionIdsResponse, error) {
	res := &promotion.GetActivityBaseInfoByTransactionIdsResponse{BaseResp: successResp()}

	promIdMapProm := make(map[int64]*promotion.ActivityBaseInfo)
	tranIdMapPromId := make(map[string]int64)
	sqlTranIds := make([]string, 0)
	for _, tranId := range in.TransactionIds {
		// 理论上tranId都是由promotionTransaction.GetUniqueKey()生成的，并不是promotionTransaction的transactionId
		// ParseUniqueKey用于兼容老数据，新的uniqueKey都是根据md5生成的不可逆
		_, promotionId, _, err := model.ParseUniqueKey(tranId)
		if err == nil {
			promIdMapProm[promotionId] = nil
			tranIdMapPromId[tranId] = promotionId
			continue
		}

		sqlTranIds = append(sqlTranIds, tranId)
	}

	if len(sqlTranIds) > 0 {
		trans, err := l.svcCtx.Dao.PromotionTransactionDao().ListByUniqueKeys(l.ctx, sqlTranIds)
		if err != nil {
			l.Errorf("get promotion transaction err: %+v", err)
		}

		for _, t := range trans {
			promIdMapProm[t.PromotionId] = nil
			tranIdMapPromId[t.NewUniqueKey] = t.PromotionId
		}
	}

	idList := utils.NewSetToSlice(promIdMapProm)
	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.IdsScope(idList), db.UnScoped())
	if err != nil {
		l.Errorf("list promotion err: %+v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
	}

	activities := make([]*promotion.ActivityBaseInfo, 0)
	activities = append(activities, PromotionListToActivityList(promotions, in.Language)...)
	for _, t := range activities {
		promIdMapProm[t.Id] = t
	}

	res.ActivityMap = make(map[string]*promotion.ActivityBaseInfo)
	for tranId, promId := range tranIdMapPromId {
		if prom, ok := promIdMapProm[promId]; ok {
			res.ActivityMap[tranId] = prom
		}
	}

	transIds := make([]string, 0, len(tranIdMapPromId))
	for transId := range tranIdMapPromId {
		transIds = append(transIds, transId)
	}

	activityTransIds := utils.Difference(in.TransactionIds, transIds)
	if len(activityTransIds) > 0 {
		allActivity, err := activity.NewActivityClient(l.svcCtx.ActivityCli.Conn()).ListBaseInfoByTransactionIds(l.ctx,
			&activity.ListByTransactionIdsRequest{CompanyId: in.CompanyId, Ids: activityTransIds})
		if err != nil {
			l.Errorf("GetCompanyActivityBaseInfo error: %v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}
		if allActivity.BaseResp != nil && allActivity.BaseResp.Code != svcErr.Success {
			res.BaseResp = packageBaseResponse(allActivity.BaseResp.Code, allActivity.BaseResp.Message)
			return res, nil
		}

		tempActivities, resp := GetActivityDetailInfo(l, allActivity.Items, in.CompanyId, in.Language)
		if resp != nil {
			res.BaseResp = resp
			return res, nil
		}
		for _, t := range tempActivities {
			res.ActivityMap[t.TransactionId] = t
		}
	}

	return res, nil
}
