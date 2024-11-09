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
	"sync"
)

const (
	Achieve = iota + 1
	Register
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

type RelationDetailRes struct {
	InviteeIds []int64
	InviterId  int64
	AgentId    int64
	Total      int64
}

func (l *GetInvitePromotionReportDetailListLogic) GetInvitePromotionReportDetailList(in *promotion.GetInvitePromotionReportDetailListRequest) (*promotion.InvitePromotionReportDetailResponse, error) {
	res := &promotion.InvitePromotionReportDetailResponse{}
	if in.InviterId < 0 || in.StartTimeStamp > in.EndTimeStamp {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	detailRes := RelationDetailRes{}
	var err error
	//只有查询的是 注册人数 才需要去users拿到邀请人的全部邀请记录，查询 达标人数 必须从本服务的数据库分页
	if in.Type == Register {
		detailRes, err = getUserIdsForRegisterUser(l, in)
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return res, err
		}
	} else if in.Type == Achieve {
		detailRes, err = getUserIdsForAchieveUser(l, in)
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return res, err
		}
	}
	in.Pagination.Total = detailRes.Total
	res.Pagination = in.Pagination

	if len(detailRes.InviteeIds) == 0 {
		getEmptyResponseForInvitePromotionReportDetailListRequest(in, res)
		return res, nil
	}

	allInviteeIds, inviterId, agentId := detailRes.InviteeIds, detailRes.InviterId, detailRes.AgentId
	//先找到所有的用户信息，找到所有不重复的uid
	uIdSet := make(map[int64]struct{})
	for _, id := range allInviteeIds {
		uIdSet[id] = struct{}{}
	}
	uIdSet[inviterId] = struct{}{}
	uIdSet[agentId] = struct{}{}

	//获取所有用户的信息
	userList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		logx.Errorf("getUsersFromUserIds failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserId(l, userList[0].CompanyId)
	if err != nil {
		logx.Errorf("getUserInfoFromUserId failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	logx.Infof("getUserInfoFromUserId:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency

	uidToUInfo := make(map[int64]*promotion.UserInfo)
	uidToCreateTime := make(map[int64]int64)
	for _, v := range userList {
		v := v
		uidToUInfo[v.Id] = &promotion.UserInfo{
			Name:       v.NickName,
			Account:    v.Account,
			Id:         v.Id,
			AgentLevel: v.AgentLevel,
		}
		//todo: 这里的数据结构并不好
		uidToCreateTime[v.Id] = v.CreateTime
	}
	//获取 被邀请人下注和充值 数据，不需要代理和邀请人的，但需要所有被邀请人的
	delete(uIdSet, inviterId)
	delete(uIdSet, agentId)

	//获取 被邀请人下注和充值 的情况
	uIdToInviterDetail, err := getUIdToInviterDetailMap(l, inviterId, currencies)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorSystem, svcErr.ErrorSystemTxt)
		return res, nil
	}

	//组装数据, 按查询的顺序来
	finalResult := make([]*promotion.InvitePromotionReportDetail, 0)
	for _, uid := range allInviteeIds {
		detail := &promotion.InvitePromotionReportDetail{}

		if v, ok := uIdToInviterDetail[uid]; ok {
			detail = v
		}
		if v, ok := uidToUInfo[inviterId]; ok {
			detail.InviterUser = v
		}
		if v, ok := uidToUInfo[uid]; ok {
			detail.InviteeUser = v
			detail.RegisterTime = uidToCreateTime[uid]
		}

		if v, ok := uidToUInfo[agentId]; ok {
			detail.AgentUser = v
		}

		finalResult = append(finalResult, detail)
	}

	totalBetCashItems, totalTopUpCashItems := getTotalCashItem(currencies, uIdToInviterDetail)

	res.Items = finalResult
	res.TotalBetItems = totalBetCashItems
	res.TotalTopUpItems = totalTopUpCashItems
	res.BaseResp = successResp()

	return res, nil
}

func getUserIdsForRegisterUser(l Logic, in *promotion.GetInvitePromotionReportDetailListRequest) (RelationDetailRes, error) {
	detailResp, err := users.NewUsersClient(l.GetSvcCtx().UsersCli.Conn()).ListInvitationDetail(l.GetCtx(), &users.ListInvitationDetailRequest{
		InviterId: in.InviterId,
		StartTime: in.StartTimeStamp,
		EndTime:   in.EndTimeStamp,
		Invitees:  in.InviteeIds,
		Pagination: &users.Pagination{
			Page:     in.Pagination.Page,
			PageSize: in.Pagination.PageSize,
		},
	})
	if err != nil || detailResp.BaseResp.Code != svcErr.Success {
		logx.Errorf("userClient.ListInvitationDetail error! err(%+v) resp(%+v)", err, detailResp)
		return RelationDetailRes{}, err
	}

	return RelationDetailRes{InviteeIds: detailResp.InviteeIds, InviterId: detailResp.InviterId, AgentId: detailResp.AgentId, Total: detailResp.Pagination.Total}, nil
}

func getUserIdsForAchieveUser(l Logic, in *promotion.GetInvitePromotionReportDetailListRequest) (RelationDetailRes, error) {
	scopes := make([]db.Scopef, 0)
	scopes = append(scopes, db.InviteStatInviter(in.InviterId))
	if len(in.InviteeIds) > 0 {
		scopes = append(scopes, db.InviteStatInInviteeIds(in.InviteeIds))
	}
	if in.StartTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeAboveScope(in.StartTimeStamp))
	}
	if in.EndTimeStamp > 0 {
		scopes = append(scopes, db.InviteStatRegisterTimeBelowScope(in.EndTimeStamp))
	}

	scopes = append(scopes, db.InviteStatDisbursedScope(true))
	scopes = append(scopes, db.DescOrder("invitee_id"))
	scopes = append(scopes, db.PaginationScope(pageTo(in.Pagination)))

	//找到所有符合条件的被邀请人的用户Id
	stats, err := l.GetSvcCtx().Dao.UserInvitationStatsDao().PageList(l.GetCtx(), scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao PageList err:%v", err)
		return RelationDetailRes{}, err
	}
	ids := RelationDetailRes{}
	for i, v := range stats {
		ids.InviteeIds = append(ids.InviteeIds, v.InviteeId)
		if i == 0 {
			ids.AgentId = v.AgentId
			ids.InviterId = v.InviterId
		}
	}
	//统计总数据条数
	scopes = scopes[:len(scopes)-1]
	total, err := l.GetSvcCtx().Dao.UserInvitationStatsDao().Count(l.GetCtx(), scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats UserInvitationStatsDao Count err:%v", err)
		return RelationDetailRes{}, err
	}
	ids.Total = total

	return ids, nil
}

func getUIdToInviterDetailMap(l Logic, inviterId int64, currencies []string) (map[int64]*promotion.InvitePromotionReportDetail, error) {
	stats, _, err := l.GetSvcCtx().Dao.UserInvitationStatsDao().List(l.GetCtx(), db.InviteStatInviter(inviterId))
	if err != nil {
		logx.Errorf("UserInvitationStatsDao List err:%v", err)
		return nil, err
	}

	uIdSet := make(map[int64]struct{})
	//统计的是该邀请人的所有被邀请用户的数据 todo: 性能影响？
	for _, v := range stats {
		uIdSet[v.InviterId] = struct{}{}
	}

	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	//获取每个用户每种货币的下注和充值金额
	mapperFunc := getUserCashItemMapFunc(l, uIdSet, currencies)
	//处理数据，按uid构建InvitePromotionReportDetail
	reducerFunc := func(pipe <-chan map[int64]map[string]CashItem, writer mr.Writer[map[int64]*promotion.InvitePromotionReportDetail], cancel func(error)) {
		uIdToDetail := make(map[int64]*promotion.InvitePromotionReportDetail)
		for cashItemMap := range pipe {
			for uid, itemMap := range cashItemMap {
				fillUserCashItemToResult(currencies, itemMap, uIdToDetail, uid)
			}
		}
		writer.Write(uIdToDetail)
	}

	//获取 邀请人下注和充值 的情况
	uIdToDetail, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.GetCtx()), mr.WithWorkers(10))
	return uIdToDetail, err
}

func getUserCashItemMapFunc(l Logic, uIdSet map[int64]struct{}, currencies []string) func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {

	return func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {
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
}

func fillUserCashItemToResult(currencies []string, itemMap map[string]CashItem, uidToDetail map[int64]*promotion.InvitePromotionReportDetail, uid int64) {
	for _, currency := range currencies {
		for _, cashCategory := range []string{CashTypeTopUp, CashTypeBet} {
			if item, ok := itemMap[currency+cashCategory]; ok {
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

func getTotalCashItem(currencies []string, uidToDetail map[int64]*promotion.InvitePromotionReportDetail) ([]*promotion.CashItem, []*promotion.CashItem) {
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

	return totalBetCashItems, totalTopUpCashItems
}
