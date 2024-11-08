package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"sort"
	"sync"
)

const (
	Register = iota
	Achieve
)

const (
	CashTypeBet   = "bet"
	CashTypeTopUp = "top_up"
)

var mu sync.Mutex

type GetInvitePromotionReportDetailListLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetInvitePromotionReportDetailListLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetInvitePromotionReportDetailListLogic {
	return &GetInvitePromotionReportDetailListLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetInvitePromotionReportDetailListLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func (l *GetInvitePromotionReportDetailListLogic) GetCtx() context.Context {
	return l.ctx
}

type CashItem struct {
	Type     string
	Amount   int64
	Currency string
}

func (l *GetInvitePromotionReportDetailListLogic) GetInvitePromotionReportDetailList(in *promotion.GetInvitePromotionReportDetailListRequest) (*promotion.InvitePromotionReportDetailResponse, error) {
	res := &promotion.InvitePromotionReportDetailResponse{}
	if in.InviterId < 0 || in.StartTimeStamp > in.EndTimeStamp {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
	scopes := make([]db.Scopef, 0)
	scopes = append(scopes, db.InviteStatInviter(in.InviterId))
	if in.StartTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeAboveScope(in.StartTimeStamp))
	}
	if in.EndTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeBelowScope(in.EndTimeStamp))
	}
	if len(in.InviteeIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviteeIds(in.InviteeIds))
	}
	if in.Type == Achieve { //达标人数，其他是注册人数不进行任何过滤
		scopes = append(scopes, db.InviteStatDisbursedScope(true))
	} else {
		return l.GetInvitePromotionReportDetailListForRegisterUser(in)
	}

	scopes = append(scopes, db.DescOrder("invitee_register_time"))
	scopes = append(scopes, db.PaginationScope(pageTo(in.Pagination)))
	//找到这个邀请人的所有 在活动期间激活的 记录
	stats, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats PageList err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	finalResult := make([]*promotion.InvitePromotionReportDetail, 0)
	//统计所有符合条件的被邀请人的累计充值金额和累计下注金额
	scopes = scopes[:len(scopes)-2] //去掉分页的scope和时间倒排的scope
	//找到所有符合条件的被邀请人的用户Id
	allInviteeIds, err := l.svcCtx.Dao.UserInvitationStatsDao().DistinctIntRow(l.ctx, "invitee_id", scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	if len(stats) == 0 {
		getEmptyResponse(in, res)
		return res, nil
	}

	//先找到所有的用户信息，找到所有不重复的uid
	uIdSet := make(map[int64]struct{})
	for _, stat := range stats {
		uIdSet[stat.InviteeId] = struct{}{}
		if _, ok := uIdSet[stat.InviterId]; !ok && stat.InviterId != 0 {
			uIdSet[stat.InviterId] = struct{}{}
		}
		if _, ok := uIdSet[stat.AgentId]; !ok && stat.AgentId != 0 {
			uIdSet[stat.AgentId] = struct{}{}
		}
	}

	//获取 用户的信息
	userList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		logx.Errorf("getUsersFromUserIds failed, err:%v", err)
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
	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserIdNoCache(l, stats[0].CompanyId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserIdNoCache failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	logx.Infof("getUserInfoFromUserIdNoCache:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency
	//获取 被邀请人下注的信息
	clear(uIdSet)
	for _, stat := range stats {
		if _, ok := uIdSet[stat.InviteeId]; !ok {
			uIdSet[stat.InviteeId] = struct{}{}
		}
	}

	for _, id := range allInviteeIds { //注意这里等于是请求了所有的invitee的数据，todo: 性能影响
		uIdSet[id] = struct{}{}
	}

	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	//获取每个用户每种货币的下注和充值金额  todo: 性能影响？
	mapperFunc := func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {
		m := make(map[int64]map[string]CashItem, len(uIdSet))
		funcs := make([]func() error, 0)
		for _, currency := range currencies {
			funcs = append(funcs, func() error {
				sum, err := getUserBetSum(l, uid, currency)
				if err != nil {
					logx.Errorf("GetUserInvitationStats getUserBetSum:%d:%s, err:%v", uid, currency, err)
					return err
				}
				err = storeCashItem(CashTypeBet, currency, sum, uid, m)
				if err != nil {
					return err
				}

				return nil
			})

			funcs = append(funcs, func() error {
				sum, err := getUserTopUpSum(l, uid, currency)
				if err != nil {
					logx.Errorf("GetUserInvitationStats getUserTopUpSum:%d:%s, err:%v", uid, currency, err)
					return err
				}
				err = storeCashItem(CashTypeTopUp, currency, sum, uid, m)
				if err != nil {
					return err
				}
				return nil
			})
		}

		if len(funcs) > 0 {
			err := mr.Finish(funcs...)
			if err != nil {
				cancel(err)
				return
			}
		}
		writer.Write(m)
	}
	//处理数据，按uid构建InvitePromotionReportDetail
	reducerFunc := func(pipe <-chan map[int64]map[string]CashItem, writer mr.Writer[map[int64]*promotion.InvitePromotionReportDetail], cancel func(error)) {
		uidToDetail := make(map[int64]*promotion.InvitePromotionReportDetail)
		for cashItemMap := range pipe {
			cashItemMap := cashItemMap
			for uid, itemMap := range cashItemMap {
				for _, currency := range currencies {
					for _, cashCategory := range []string{CashTypeTopUp, CashTypeBet} {
						if item, ok := itemMap[currency+cashCategory]; ok {
							//fmt.Println("uid ---- ", uid, currency, cashCategory, item)
							if _, ok := uidToDetail[uid]; !ok {
								uidToDetail[uid] = &promotion.InvitePromotionReportDetail{
									BetList:   make([]*promotion.CashItem, 0),
									TopUpList: make([]*promotion.CashItem, 0),
								}
							}
							pItem := &promotion.CashItem{
								Currency: item.Currency,
								Amount:   item.Amount,
							}
							if cashCategory == CashTypeBet {
								uidToDetail[uid].BetList = append(uidToDetail[uid].BetList, pItem)
							} else {
								uidToDetail[uid].TopUpList = append(uidToDetail[uid].TopUpList, pItem)
							}
						}
					}
				}
			}
		}
		writer.Write(uidToDetail)
	}

	//获取 邀请人下注和充值 的情况
	uidToDetail, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.ctx), mr.WithWorkers(10))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	//组装数据, 按查询的顺序来
	for _, stat := range stats {
		stat := stat
		detail := &promotion.InvitePromotionReportDetail{}

		if v, ok := uidToDetail[stat.InviteeId]; ok {
			detail = v
		}
		if v, ok := uidToUInfo[stat.InviterId]; ok {
			detail.InviterUser = v
		}
		if v, ok := uidToUInfo[stat.InviteeId]; ok {
			detail.InviteeUser = v
		}
		if stat.AgentId > 0 {
			if v, ok := uidToUInfo[stat.AgentId]; ok {
				detail.AgentUser = v
			}
		}
		detail.RegisterTime = stat.InviteeRegisterTime
		finalResult = append(finalResult, detail)
	}

	totalBetCashItems := make([]*promotion.CashItem, 0)
	totalTopUpCashItems := make([]*promotion.CashItem, 0)
	for _, c := range currencies {
		c := c
		totalBetCashItems = append(totalBetCashItems, &promotion.CashItem{
			Currency: c,
			Amount:   0,
		})
		totalTopUpCashItems = append(totalTopUpCashItems, &promotion.CashItem{
			Currency: c,
			Amount:   0,
		})
	}

	for _, v := range uidToDetail {
		for i, item := range v.BetList {
			totalBetCashItems[i].Amount += item.Amount
		}
		for i, item := range v.TopUpList {
			totalTopUpCashItems[i].Amount += item.Amount
		}
	}

	res.TotalBetItems = totalBetCashItems
	res.TotalTopUpItems = totalTopUpCashItems
	res.BaseResp = successResp()
	res.Items = finalResult
	in.Pagination.Total = int64(len(allInviteeIds))
	res.Pagination = in.Pagination

	return res, nil
}

func (l *GetInvitePromotionReportDetailListLogic) GetInvitePromotionReportDetailListForRegisterUser(in *promotion.GetInvitePromotionReportDetailListRequest) (*promotion.InvitePromotionReportDetailResponse, error) {
	res := &promotion.InvitePromotionReportDetailResponse{}

	//只有查询的是 注册人数 才需要去users拿到邀请人的全部邀请记录，查询 达标人数 在本服务的表中肯定存在
	allRelationMap, err := getUserInviteRelation(l, in.InviterId)
	if err != nil {
		logx.Errorf("GetUserInvitationStats PageList err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	allRelation, ok := allRelationMap[in.InviterId]

	if !ok || len(allRelation.List) == 0 {
		getEmptyResponse(in, res)
		return res, nil
	}

	//按搜索条件 从所有关系 找到需要数据
	inviteeUsers := allRelation.List
	sort.Slice(inviteeUsers, func(i, j int) bool { //先按时间倒排
		return inviteeUsers[i].CreateTime > inviteeUsers[j].CreateTime
	})
	//按 搜索中的 被邀请人过滤
	if len(in.InviteeIds) > 0 {
		inviteeUsers = paginate(inviteeUsers, int(in.Pagination.Page), int(in.Pagination.PageSize))
	}
	//按 搜索中的 开始时间过滤
	filterInviteeUsers := make([]*users.InvitationRelation, 0)
	if in.StartTimeStamp > 0 {
		for _, v := range inviteeUsers {
			if v.CreateTime >= in.StartTimeStamp {
				filterInviteeUsers = append(filterInviteeUsers, v)
			}
		}
	}

	inviteeUsers = append([]*users.InvitationRelation{}, filterInviteeUsers...)
	filterInviteeUsers = filterInviteeUsers[:0]
	//按 搜索中的 结束时间过滤
	if in.EndTimeStamp > 0 {
		for _, v := range inviteeUsers {
			if v.CreateTime <= in.EndTimeStamp {
				filterInviteeUsers = append(filterInviteeUsers, v)
			}
		}
	}

	if len(filterInviteeUsers) == 0 {
		getEmptyResponse(in, res)
		return res, nil
	}

	//找到这个邀请人的 所有被邀请人id
	allInviteeIds := make([]int64, 0)
	for _, v := range filterInviteeUsers {
		allInviteeIds = append(allInviteeIds, v.InviteeId)
	}

	finalResult := make([]*promotion.InvitePromotionReportDetail, 0)

	//先找到所有的用户信息，找到所有不重复的uid，注意这里没有agentID
	uIdSet := make(map[int64]struct{})
	for _, user := range filterInviteeUsers {
		uIdSet[user.InviteeId] = struct{}{}
		uIdSet[user.InviterId] = struct{}{}
	}

	//获取 被邀请人 的用户的信息
	userList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		logx.Errorf("getUsersFromUserIds failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	userIdToAgentId := make(map[int64]int64)
	for _, user := range userList {
		userIdToAgentId[user.Id] = user.AgentId
	}

	//获取被邀请人用户的 agent 的用户信息，因为结果中需要
	clear(uIdSet)
	for _, v := range userList {
		v := v
		if _, ok := uIdSet[v.AgentId]; !ok {
			uIdSet[v.AgentId] = struct{}{}
		}
	}
	agentList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		logx.Errorf("getUsersFromUserIds failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	userList = append(userList, agentList...)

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
	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserIdNoCache(l, userList[0].CompanyId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserIdNoCache failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	logx.Infof("getUserInfoFromUserIdNoCache:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency
	//获取 被邀请人下注和充值 数据
	clear(uIdSet)
	for _, user := range filterInviteeUsers {
		uIdSet[user.InviteeId] = struct{}{}
	}

	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	//获取每个用户每种货币的下注和充值金额  todo: 性能影响？
	mapperFunc := func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {
		m := make(map[int64]map[string]CashItem, len(uIdSet))
		funcs := make([]func() error, 0)
		for _, currency := range currencies {
			funcs = append(funcs, func() error {
				sum, err := getUserBetSum(l, uid, currency)
				if err != nil {
					logx.Errorf("GetUserInvitationStats getUserBetSum:%d:%s, err:%v", uid, currency, err)
					return err
				}
				err = storeCashItem(CashTypeBet, currency, sum, uid, m)
				if err != nil {
					return err
				}

				return nil
			})

			funcs = append(funcs, func() error {
				sum, err := getUserTopUpSum(l, uid, currency)
				if err != nil {
					logx.Errorf("GetUserInvitationStats getUserTopUpSum:%d:%s, err:%v", uid, currency, err)
					return err
				}
				err = storeCashItem(CashTypeTopUp, currency, sum, uid, m)
				if err != nil {
					return err
				}
				return nil
			})
		}

		if len(funcs) > 0 {
			err := mr.Finish(funcs...)
			if err != nil {
				cancel(err)
				return
			}
		}
		writer.Write(m)
	}
	//处理数据，按uid构建InvitePromotionReportDetail
	reducerFunc := func(pipe <-chan map[int64]map[string]CashItem, writer mr.Writer[map[int64]*promotion.InvitePromotionReportDetail], cancel func(error)) {
		uidToDetail := make(map[int64]*promotion.InvitePromotionReportDetail)
		for cashItemMap := range pipe {
			cashItemMap := cashItemMap
			for uid, itemMap := range cashItemMap {
				for _, currency := range currencies {
					for _, cashCategory := range []string{CashTypeTopUp, CashTypeBet} {
						if item, ok := itemMap[currency+cashCategory]; ok {
							//fmt.Println("uid ---- ", uid, currency, cashCategory, item)
							if _, ok := uidToDetail[uid]; !ok {
								uidToDetail[uid] = &promotion.InvitePromotionReportDetail{
									BetList:   make([]*promotion.CashItem, 0),
									TopUpList: make([]*promotion.CashItem, 0),
								}
							}
							pItem := &promotion.CashItem{
								Currency: item.Currency,
								Amount:   item.Amount,
							}
							if cashCategory == CashTypeBet {
								uidToDetail[uid].BetList = append(uidToDetail[uid].BetList, pItem)
							} else {
								uidToDetail[uid].TopUpList = append(uidToDetail[uid].TopUpList, pItem)
							}
						}
					}
				}
			}
		}
		writer.Write(uidToDetail)
	}

	//获取 邀请人下注和充值 的情况
	uidToDetail, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.ctx), mr.WithWorkers(10))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	//组装数据, 按查询的顺序来
	for _, user := range inviteeUsers {
		user := user
		detail := &promotion.InvitePromotionReportDetail{}

		if v, ok := uidToDetail[user.InviteeId]; ok {
			detail = v
		}
		if v, ok := uidToUInfo[user.InviterId]; ok {
			detail.InviterUser = v
		}
		if v, ok := uidToUInfo[user.InviteeId]; ok {
			detail.InviteeUser = v
		}

		if agentId, ok := userIdToAgentId[user.InviteeId]; ok {
			if v, ok := uidToUInfo[agentId]; ok {
				detail.AgentUser = v
			}
		}

		detail.RegisterTime = user.CreateTime
		finalResult = append(finalResult, detail)
	}

	totalBetCashItems := make([]*promotion.CashItem, 0)
	totalTopUpCashItems := make([]*promotion.CashItem, 0)
	for _, c := range currencies {
		c := c
		totalBetCashItems = append(totalBetCashItems, &promotion.CashItem{
			Currency: c,
			Amount:   0,
		})
		totalTopUpCashItems = append(totalTopUpCashItems, &promotion.CashItem{
			Currency: c,
			Amount:   0,
		})
	}

	for _, v := range uidToDetail {
		for i, item := range v.BetList {
			totalBetCashItems[i].Amount += item.Amount
		}
		for i, item := range v.TopUpList {
			totalTopUpCashItems[i].Amount += item.Amount
		}
	}

	res.TotalBetItems = totalBetCashItems
	res.TotalTopUpItems = totalTopUpCashItems
	res.BaseResp = successResp()
	res.Items = finalResult

	in.Pagination.Total = int64(len(filterInviteeUsers))
	res.Pagination = in.Pagination

	return res, nil
}

func getEmptyResponse(in *promotion.GetInvitePromotionReportDetailListRequest, res *promotion.InvitePromotionReportDetailResponse) {
	in.Pagination.Total = 0
	res.Items = make([]*promotion.InvitePromotionReportDetail, 0)
	res.TotalBetItems = make([]*promotion.CashItem, 0)
	res.TotalTopUpItems = make([]*promotion.CashItem, 0)
	res.Pagination = in.Pagination
	res.BaseResp = successResp()
}
