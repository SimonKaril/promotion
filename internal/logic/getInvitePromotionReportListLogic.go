package logic

import (
	"context"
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
	inviterIds, err := l.svcCtx.Dao.UserInvitationStatsDao().InviterIdListGroupInviterOrderTime(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats InviterIdListGroupInviterOrderTime err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	result := make([]*promotion.InvitePromotionReportItem, 0, 10)
	if len(inviterIds) > 0 {
		//找到这些 邀请人 的所有记录
		stats, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, db.InviteStatInInviterIds(inviterIds), db.DescOrder("invitee_register_time"))
		if err != nil {
			logx.Errorf("GetUserInvitationStats PageList err:%v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
		//获取 邀请人 所对应的被邀请人 map
		inviterIdToStatsMap := make(map[int64][]model.UserInvitationStat)
		for _, stat := range stats {
			stat := stat
			inviterIdToStatsMap[stat.InviterId] = append(inviterIdToStatsMap[stat.InviterId], stat)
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
			if _, ok := uIdSet[stat.InviteeId]; !ok {
				uIdSet[stat.InviteeId] = struct{}{}
			}
			if _, ok := uIdSet[stat.AgentId]; !ok {
				uIdSet[stat.AgentId] = struct{}{}
			}
		}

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

		for _, inviterId := range inviterIds {
			inviterId := inviterId
			item := &promotion.InvitePromotionReportItem{Items: make([]*promotion.CashItem, 0)}
			if v, ok := uidToUInfo[inviterId]; ok {
				item.InviterUser = v
			}

			item.AgentUser = &promotion.UserInfo{}
			if stats, ok := inviterIdToStatsMap[inviterId]; ok {
				if stats[0].AgentId > 0 {
					if v, ok := uidToUInfo[stats[0].AgentId]; ok {
						item.AgentUser = v
					}
				}

				for _, stat := range stats {
					if stat.Disbursed {
						item.AchieveUsers++
					}
					item.RegisterUsers++
				}
			}

			if transactions, ok := inviterIdToTransactionMap[inviterId]; ok {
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

	//统计所有注册和达标人数
	scopes = scopes[:len(scopes)-1] //去掉分页的scope
	registerCount, err := l.svcCtx.Dao.UserInvitationStatsDao().Count(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	scopes = append(scopes, db.InviteStatDisbursedScope(true)) //达标人数
	achieveCount, err := l.svcCtx.Dao.UserInvitationStatsDao().Count(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	//统计 总数据条数
	scopes = scopes[:len(scopes)-1] //去掉上面的scope
	distinctRows, err := l.svcCtx.Dao.UserInvitationStatsDao().DistinctIntRow(l.ctx, "inviter_id", scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao CountInviterIdListGroupInviterOrderTime err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	//统计 总的获取奖金
	scopes = append(scopes)
	transactionExts, err := l.svcCtx.Dao.PromotionTransactionDao().FindTransactions(l.ctx,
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
	for _, t := range transactionExts {
		res.Bonus = append(res.Bonus, &promotion.CashItem{
			Currency: t.Currency,
			Amount:   t.TotalAmount.IntPart(),
		})
	}

	res.TotalRegisterUsers = registerCount
	res.TotalAchieveUsers = achieveCount

	res.BaseResp = successResp()
	res.Items = result

	in.Pagination.Total = int64(len(distinctRows))
	res.Pagination = in.Pagination

	return res, nil
}
