package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"sort"
)

const (
	SPLIT_IN_SIZE         = 1000
	CONCURRNT_WORKER_SIZE = 20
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

	relationResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListInviteRelation(l.ctx, &users.ListInviteRelationRequest{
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
		logx.Errorf("userClient.ListInviteRelation error! err(%+v) resp(%+v)", err, relationResp)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	inviterIds := make([]int64, 0)
	uIdSet := make(map[int64]struct{})
	for _, v := range relationResp.List {
		inviterIds = append(inviterIds, v.InviterId)
		uIdSet[v.InviterId] = struct{}{}
		uIdSet[v.AgentId] = struct{}{}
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

		//获取 userInfo map
		uIdToUInfo, err := l.getUIdToUInfoMap(uIdSet)
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, nil
		}
		//组装数据
		result, err = l.getResultItems(inviterIds, relationResp.List, uIdToUInfo, inviterIdToInviteesMap)
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, nil
		}
	}

	achieveCount, err := l.getTotalAchieveUsersCount(in)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Bonus, err = l.getTotalBonus(in)
	if err != nil {
		logx.Errorf("GetUserInvitationStats getTotalBonus err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.TotalRegisterUsers = relationResp.TotalInvitee
	res.TotalAchieveUsers = achieveCount

	res.BaseResp = successResp()
	res.Items = result

	in.Pagination.Total = relationResp.TotalInviter
	res.Pagination = in.Pagination

	return res, nil
}

func (l *GetInvitePromotionReportListLogic) getUIdToUInfoMap(uIdSet map[int64]struct{}) (map[int64]*promotion.UserInfo, error) {
	//获取所有用户信息
	userList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		logx.Errorf("getUIdToUInfoMap uidSet:(+%v) err:(+%v)", uIdSet, err)
		return nil, err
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

	return uidToUInfo, err
}

func (l *GetInvitePromotionReportListLogic) getResultItems(inviterIds []int64, list []*users.InvitationRelation, uIdToUInfo map[int64]*promotion.UserInfo, uIdToInviteesMap map[int64][]model.UserInvitationStat) ([]*promotion.InvitePromotionReportItem, error) {
	//获取 邀请人 所对应的 邀请活动的 transaction
	transactions, err := l.svcCtx.Dao.PromotionTransactionDao().ListByGroup(l.ctx, db.UserIdsInScope(inviterIds), db.PromotionKeyScope(int32(promotion.PromotionType_PromotionTypeInvite)), db.PromotionSourceScope(promEnum.PromotionAwardSourceInviter))
	if err != nil {
		logx.Errorf("GetUserInvitationStats PromotionTransactionDao ListByGroup err:%v", err)
		return nil, err
	}

	//获取 邀请人 所对应的 transaction map
	uIdToTransactionMap := make(map[int64][]model.PromotionTransactionExt)
	for _, transaction := range transactions {
		uIdToTransactionMap[transaction.UserId] = append(uIdToTransactionMap[transaction.UserId], transaction)
	}

	result := make([]*promotion.InvitePromotionReportItem, 0, len(uIdToUInfo))
	for _, v := range list {
		v := v
		item := &promotion.InvitePromotionReportItem{Items: make([]*promotion.CashItem, 0)}
		if v, ok := uIdToUInfo[v.InviterId]; ok {
			item.InviterUser = v
		}

		if v, ok := uIdToUInfo[v.AgentId]; ok {
			item.AgentUser = v
		}

		//统计每个inviter的达标人数，如果没有找到inviterId对应的invitee，证明不是活动期间产生的数据
		if stats, ok := uIdToInviteesMap[v.InviterId]; ok {
			for _, stat := range stats {
				if stat.Disbursed {
					item.AchieveUsers++
				}
			}
		}
		//统计 邀请人的总邀请人数，也就是 注册人数
		item.RegisterUsers = v.InviteeNum
		//统计 邀请人获取的总奖金
		if transactions, ok := uIdToTransactionMap[v.InviterId]; ok {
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

	return result, nil
}

func (l *GetInvitePromotionReportListLogic) getTotalAchieveUsersCount(in *promotion.GetInvitePromotionReportListRequest) (int64, error) {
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

	return achieveCount, err
}

func (l *GetInvitePromotionReportListLogic) getTotalBonus(in *promotion.GetInvitePromotionReportListRequest) ([]*promotion.CashItem, error) {
	scopes := make([]db.Scopef, 0)

	//通过下面三个条件找到 邀请人ids
	if len(in.InviteeIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviteeIds(in.InviteeIds))
	}
	if in.StartTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeAboveScope(in.StartTimeStamp))
	}
	if in.EndTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeBelowScope(in.EndTimeStamp))
	}
	scopes = append(scopes, db.PromotionCompanyScope(in.CompanyId))

	inviterIds := in.InviterIds
	if len(scopes) > 1 {
		ids, err := l.svcCtx.Dao.UserInvitationStatsDao().DistinctIntRow(l.ctx, "inviter_id", scopes...)
		if err != nil {
			return nil, err
		}
		//这里的长度为0只有一层意思，就是没有邀请人的筛选项，如果有但没查询到会在gateway直接return
		if len(inviterIds) == 0 {
			inviterIds = ids
		} else {
			inviterIds = IntersectionList(&in.InviterIds, &ids)
		}
	}

	scopes = scopes[:0]
	scopes = append(scopes, db.PromotionCompanyScope(in.CompanyId))
	scopes = append(scopes, db.PromotionSourceScope(promEnum.PromotionAwardSourceInviter))
	scopes = append(scopes, db.Selects("currency", "SUM(amount) as total_amount"))
	scopes = append(scopes, db.Groups("currency"))

	//todo: 如果数组很大，这里IN性能会很差，先通过拆分数组多次查询来解决
	currencyToAmount := make(map[string]decimal.Decimal)
	scopesList := make([][]db.Scopef, 0, len(inviterIds)/SPLIT_IN_SIZE+1)
	if len(inviterIds) == 0 {
		scopesList = append(scopesList, scopes)
	}

	for start := 0; start < len(inviterIds); start += SPLIT_IN_SIZE {
		end := start + SPLIT_IN_SIZE
		if end > len(inviterIds) {
			end = len(inviterIds)
		}
		copyScopes := make([]db.Scopef, len(scopes))
		copy(copyScopes, scopes)
		copyScopes = append(copyScopes, db.UserIdsInScope(inviterIds[start:end]))
		scopesList = append(scopesList, copyScopes)
	}

	bonus, err := mr.MapReduce(func(source chan<- []db.Scopef) {
		for _, scopes := range scopesList {
			source <- scopes
		}
	}, func(scopes []db.Scopef, writer mr.Writer[[]model.PromotionTransactionExt], cancel func(error)) {
		//统计 总的获取奖金
		transactions, err := l.svcCtx.Dao.PromotionTransactionDao().FindInviterTransactions(l.ctx, scopes...)
		if err != nil {
			logx.Errorf("getTotalBonus FindInviterTransactions error:+%v", err)
			cancel(err)
		}

		writer.Write(transactions)
	}, func(pipe <-chan []model.PromotionTransactionExt, writer mr.Writer[[]*promotion.CashItem], cancel func(error)) {
		for transactions := range pipe {
			for _, transaction := range transactions {
				if v, ok := currencyToAmount[transaction.Currency]; ok {
					v.Add(transaction.TotalAmount)
					currencyToAmount[transaction.Currency] = v
				} else {
					currencyToAmount[transaction.Currency] = transaction.TotalAmount
				}
			}
		}

		bonus := make([]*promotion.CashItem, 0)
		for k, v := range currencyToAmount {
			bonus = append(bonus, &promotion.CashItem{
				Currency: k,
				Amount:   v.IntPart(),
			})
		}
		sort.Slice(bonus, func(i, j int) bool {
			return bonus[i].Currency < bonus[j].Currency
		})

		writer.Write(bonus)
	}, mr.WithWorkers(CONCURRNT_WORKER_SIZE))

	if err != nil {
		return nil, err
	}

	return bonus, nil
}
