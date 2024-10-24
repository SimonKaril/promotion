package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
)

type GetInvitePromotionReportListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetInvitePromotionReportListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetInvitePromotionReportListLogic {
	return &GetInvitePromotionReportListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetInvitePromotionReportListLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func (l *GetInvitePromotionReportListLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetInvitePromotionReportListLogic) GetInvitePromotionReportList(in *promotion.GetInvitePromotionReportListRequest) (*promotion.InvitePromotionReportListResponse, error) {

	res := &promotion.InvitePromotionReportListResponse{}

	if in.StartTimeStamp < 0 || in.EndTimeStamp < 0 || in.AgentId < 0 || in.CompanyId < 0 || in.StartTimeStamp < in.EndTimeStamp {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	scopes := make([]db.Scopef, 0)
	if in.CompanyId > 0 {
		scopes = append(scopes, db.InviteStatCompanyScope(in.CompanyId))
	}
	if in.AgentId > 0 {
		scopes = append(scopes, db.InviteStatAgentIdScope(in.AgentId))
	}
	if len(in.InviterIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviterIds(in.InviterIds))
	}
	if len(in.InviteeIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviteeIds(in.InviteeIds))
	}
	if in.StartTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeAboveScope(in.StartTimeStamp))
	}
	if in.EndTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeBelowScope(in.EndTimeStamp))
	}

	scopes = append(scopes, db.PaginationScope(pageTo(in.Pagination)))
	//按inviterId分组并按invitee_register_time时间排序得到最近的pageSize个inviterId
	inviterIds, total, err := l.svcCtx.Dao.UserInvitationStatsDao().InviterIdListGroupInviterOrderTime(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats InviterIdListGroupInviterOrderTime err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, err
	}
	//找到这些 邀请人 的所有记录
	stats, _, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, db.InviteStatInInviterIds(inviterIds), db.DescOrder("invitee_register_time"))
	if err != nil {
		logx.Errorf("GetUserInvitationStats PageList err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, err
	}
	//获取 邀请人 所对应的被邀请人 map
	inviterIdToStatsMap := make(map[int64][]model.UserInvitationStat)
	for _, stat := range stats {
		stat := stat
		inviterIdToStatsMap[stat.InviterId] = append(inviterIdToStatsMap[stat.InviterId], stat)
	}

	//获取 邀请人 所对应的transaction
	transactions, err := l.svcCtx.Dao.PromotionTransactionDao().ListByGroup(l.ctx, db.UserIdsInScope(inviterIds))
	if err != nil {
		logx.Errorf("GetUserInvitationStats PromotionTransactionDao ListByGroup err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, err
	}

	//获取 邀请人 所对应的 transaction map
	inviterIdToTransactionMap := make(map[int64][]model.PromotionTransactionExt)
	for _, transaction := range transactions {
		inviterIdToTransactionMap[transaction.UserId] = append(inviterIdToTransactionMap[transaction.UserId], transaction)
	}

	uIdSet := make(map[int64]struct{})
	for _, stat := range stats {
		uIdSet[stat.InviteeId] = struct{}{}
		if _, ok := uIdSet[stat.InviterId]; !ok {
			uIdSet[stat.InviterId] = struct{}{}
		}
		if _, ok := uIdSet[stat.InviteeId]; !ok {
			uIdSet[stat.InviteeId] = struct{}{}
		}
		if _, ok := uIdSet[stat.AgentId]; !ok {
			uIdSet[stat.AgentId] = struct{}{}
		}
	}

	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	mapperFunc := func(uid int64, writer mr.Writer[*promotion.UserInfo], cancel func(error)) {
		user, err := getUserInfoFromUserId(l, uid)
		if err != nil {
			logx.Errorf("GetUserInvitationStats getUserInfoFromUserId:%d, err:%v", uid, err)
			cancel(err)
			return
		}

		writer.Write(user.User)
	}

	reducerFunc := func(pipe <-chan *promotion.UserInfo, writer mr.Writer[[]*promotion.InvitePromotionReportItem], cancel func(error)) {
		uidToUInfo := make(map[int64]*promotion.UserInfo)
		for v := range pipe {
			v := v
			uidToUInfo[v.Id] = v
		}
		result := make([]*promotion.InvitePromotionReportItem, 0, 10)
		for _, inviterId := range inviterIds {
			inviterId := inviterId
			item := &promotion.InvitePromotionReportItem{Items: make([]*promotion.CashItem, 0)}
			item.InviterUser = uidToUInfo[inviterId]

			item.AgentUser = &promotion.UserInfo{}
			stats := inviterIdToStatsMap[inviterId]
			if stats[0].AgentId > 0 {
				item.AgentUser = uidToUInfo[stats[0].AgentId]
			}

			for _, stat := range stats {
				if stat.Disbursed {
					item.AchieveUsers++
				}
				item.RegisterUsers++
			}

			transactions := inviterIdToTransactionMap[inviterId]
			for _, transaction := range transactions {
				transaction := transaction
				item.Items = append(item.Items, &promotion.CashItem{
					Currency: transaction.Currency,
					Amount:   transaction.TotalAmount.IntPart(),
				})
			}

			result = append(result, item)
		}

		writer.Write(result)
	}

	result, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.ctx), mr.WithWorkers(20))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	res.BaseResp = successResp()
	res.Items = result

	in.Pagination.Total = total
	res.Pagination = in.Pagination

	return res, nil
}
