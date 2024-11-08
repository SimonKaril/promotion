package logic

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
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

	if in.StartTimeStamp < 0 || in.EndTimeStamp < 0 || in.AgentId < 0 || in.CompanyId < 0 || in.StartTimeStamp > in.EndTimeStamp {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	relationResp, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).ListInviteRelation(l.GetCtx(), &users.ListInviteRelationRequest{
		CompanyId: in.CompanyId,
		InviterId: in.InviterIds,
		StartTime: in.StartTimeStamp,
		EndTime:   in.EndTimeStamp,
		InviteeId: in.InviteeIds,
		Pagination: &users.Pagination{
			Page:     in.Pagination.Page,
			PageSize: in.Pagination.PageSize,
		},
	})
	if err != nil || relationResp.BaseResp.Code != svcErr.Success {
		return nil, fmt.Errorf("userClient.ListInviteRelation error! err(%+v) resp(%+v)", err, relationResp)
	}

	inviterIds := make([]int64, 0)
	for _, v := range relationResp.List {
		inviterIds = append(inviterIds, v.InviterId)
	}

	result := make([]*promotion.InvitePromotionReportItem, 0, in.Pagination.PageSize)
	if len(inviterIds) > 0 {
		//找到这些 邀请人 的所有记录
		stats, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, db.InviteStatInInviterIds(inviterIds))
		if err != nil {
			logx.Errorf("GetUserInvitationStats PageList err:%v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
		//获取 邀请人 所对应的 被邀请人 map
		inviterIdToInviteesMap := make(map[int64][]model.UserInvitationStat)
		for _, stat := range stats {
			stat := stat
			inviterIdToInviteesMap[stat.InviterId] = append(inviterIdToInviteesMap[stat.InviterId], stat)
		}

		//获取 邀请人 所对应的 邀请活动的 transaction
		transactions, err := l.svcCtx.Dao.PromotionTransactionDao().ListByGroup(l.ctx, db.UserIdsInScope(inviterIds), db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)))
		if err != nil {
			logx.Errorf("GetUserInvitationStats PromotionTransactionDao ListByGroup err:%v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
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
			if _, ok := uIdSet[stat.AgentId]; !ok {
				uIdSet[stat.AgentId] = struct{}{}
			}
		}
		//获取所有用户信息
		userList, err := getUsersFromUserIds(l, uIdSet)
		if err != nil {
			logx.Errorf("GetUserInvitationStats getUsersFromUserIds uidSet:(+%v) err:(+%v)", uIdSet, err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}

		uidToUInfo := make(map[int64]*promotion.UserInfo)
		for _, v := range userList {
			v := v
			uidToUInfo[v.Id] = &promotion.UserInfo{
				Name:       v.NickName,
				Account:    v.Account,
				Id:         v.Id,
				AgentLevel: v.AgentLevel,
			}
		}

		for _, v := range relationResp.List {
			v := v
			item := &promotion.InvitePromotionReportItem{Items: make([]*promotion.CashItem, 0)}
			if v, ok := uidToUInfo[v.InviterId]; ok {
				item.InviterUser = v
			}

			if v, ok := uidToUInfo[v.AgentId]; ok {
				item.AgentUser = v
			}

			//统计每个inviter的达标人数，如果没有找到inviterId对应的invitee，证明不是活动期间产生的数据
			if stats, ok := inviterIdToInviteesMap[v.InviterId]; ok {
				for _, stat := range stats {
					if stat.Disbursed {
						item.AchieveUsers++
					}
				}
			}
			//统计 邀请人的总邀请人数，也就是 注册人数
			item.RegisterUsers = v.InviteeNum
			//统计 邀请人获取的总奖金
			if transactions, ok := inviterIdToTransactionMap[v.InviterId]; ok {
				for _, transaction := range transactions {
					transaction := transaction
					item.Items = append(item.Items, &promotion.CashItem{
						Currency: transaction.Currency,
						Amount:   transaction.TotalAmount.IntPart(),
					})
				}
			}

			result = append(result, item)
		}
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

	//统计所有的达标人数，注册人数由users统计，总邀请人数也就是数据的total也由users统计
	scopes = append(scopes, db.InviteStatDisbursedScope(true))
	achieveCount, err := l.svcCtx.Dao.UserInvitationStatsDao().Count(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	//统计 总的获取奖金，总奖金只和inviterIds有关，和别的查询条件无关
	scopes = append(scopes)
	transactions, err := l.svcCtx.Dao.PromotionTransactionDao().FindTransactions(l.ctx,
		db.UserIdsInScope(inviterIds),
		db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)),
		db.Selects("currency", "SUM(amount) as total_amount"),
		db.Groups("currency"))
	if err != nil {
		logx.Errorf("GetUserInvitationStats PromotionTransactionDao FindTransactions err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Bonus = make([]*promotion.CashItem, 0)
	for _, t := range transactions {
		res.Bonus = append(res.Bonus, &promotion.CashItem{
			Currency: t.Currency,
			Amount:   t.TotalAmount.IntPart(),
		})
	}

	res.TotalRegisterUsers = relationResp.TotalInvitee
	res.TotalAchieveUsers = achieveCount

	res.BaseResp = successResp()
	res.Items = result

	in.Pagination.Total = relationResp.TotalInviter
	res.Pagination = in.Pagination

	return res, nil
}
