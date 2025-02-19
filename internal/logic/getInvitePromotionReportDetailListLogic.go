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

	UserIdsSize = 500
)

var detailMu sync.Mutex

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

	detailRes, err := l.getUserIdsRelatedInvitee(in, res)
	if err != nil {
		return res, nil
	}
	if len(detailRes.InviteeIds) == 0 {
		return emptyResponseForInvitePromotionReportDetailListRequest(in, res)
	}

	allInviteeIds, inviterId, agentId := detailRes.InviteeIds, detailRes.InviterId, detailRes.AgentId
	//先找到所有的用户信息，找到所有不重复的uid
	uIdSet := UniqueSet(allInviteeIds)
	uIdSet[inviterId] = struct{}{}
	uIdSet[agentId] = struct{}{}

	//获取所有用户的信息
	userList, err := getUsersFromUserIds(l, uIdSet)
	if err != nil {
		l.Errorf("getUsersFromUserIds failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	//获取公司的currency，因为用户的currency可能是空
	companyInfo, err := getUserInfoFromUserId(l, userList[0].CompanyId)
	if err != nil {
		l.Errorf("getUserInfoFromUserId failed, err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	l.Infof("getUserInfoFromUserId:%d, user: %+v", companyInfo.CompanyId, companyInfo)
	currencies := companyInfo.OpenCurrency

	uIdToUInfo := make(map[int64]*promotion.UserInfo)
	uIdToCreateTime := make(map[int64]int64)
	for _, v := range userList {
		v := v
		uIdToUInfo[v.Id] = &promotion.UserInfo{
			Name:       v.NickName,
			Account:    v.Account,
			Id:         v.Id,
			AgentLevel: v.AgentLevel,
		}
		uIdToCreateTime[v.Id] = v.CreateTime
	}

	//获取 被邀请人下注和充值 的情况
	uIdToInviterDetail, err := l.getUIdToInviterDetailMap(inviterId, currencies, in)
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
		if v, ok := uIdToUInfo[inviterId]; ok {
			detail.InviterUser = v
		}
		if v, ok := uIdToUInfo[uid]; ok {
			detail.InviteeUser = v
			detail.RegisterTime = uIdToCreateTime[uid]
		}

		if v, ok := uIdToUInfo[agentId]; ok {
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

func (l *GetInvitePromotionReportDetailListLogic) getUserIdsRelatedInvitee(in *promotion.GetInvitePromotionReportDetailListRequest, res *promotion.InvitePromotionReportDetailResponse) (RelationDetailRes, error) {
	//只有查询的是 注册人数 才需要去users拿到邀请人的全部邀请记录，查询 达标人数 必须从本服务的数据库分页
	detailRes := RelationDetailRes{}
	var err error
	if in.Type == Register {
		detailRes, err = l.getUserIdsRelatedInviteeForRegisterUser(in)
		if err != nil {
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
			return detailRes, err
		}
	} else if in.Type == Achieve {
		detailRes, err = l.getUserIdsRelatedInviteeForAchieveUser(in)
		if err != nil {
			l.Errorf("getUserIdsRelatedInviteeForAchieveUser err:%+v", err)
			res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
			return detailRes, err
		}
	}

	in.Pagination.Total = detailRes.Total
	res.Pagination = in.Pagination

	return detailRes, nil
}

func (l *GetInvitePromotionReportDetailListLogic) getUserIdsRelatedInviteeForRegisterUser(in *promotion.GetInvitePromotionReportDetailListRequest) (RelationDetailRes, error) {
	detailResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListInvitationDetail(l.ctx, &users.ListInvitationDetailRequest{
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
		l.Errorf("getUserIdsRelatedInviteeForRegisterUser err:%+v response:%+v", err, detailResp)
		return RelationDetailRes{}, err
	}

	return RelationDetailRes{InviteeIds: detailResp.InviteeIds, InviterId: detailResp.InviterId, AgentId: detailResp.AgentId, Total: detailResp.Pagination.Total}, nil
}

func (l *GetInvitePromotionReportDetailListLogic) getUserIdsRelatedInviteeForAchieveUser(in *promotion.GetInvitePromotionReportDetailListRequest) (RelationDetailRes, error) {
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
	stats, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, scopes...)
	if err != nil {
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
	total, err := l.svcCtx.Dao.UserInvitationStatsDao().Count(l.ctx, scopes...)
	if err != nil {
		return RelationDetailRes{}, err
	}
	ids.Total = total

	return ids, nil
}

func (l *GetInvitePromotionReportDetailListLogic) getUIdToInviterDetailMap(inviterId int64, currencies []string, in *promotion.GetInvitePromotionReportDetailListRequest) (map[int64]*promotion.InvitePromotionReportDetail, error) {
	uIdSet := make(map[int64]struct{})
	if in.Type == Register { //如果是注册人数，则用users模块返回的users
		for page := 1; ; page++ {
			detailRes, err := l.getAllUserIdsRelatedInvitee(in, int64(page))
			if err != nil {
				l.Errorf("getAllUserIdsRelatedInvitee err:%v", err)
				return nil, err
			}
			for _, v := range detailRes.InviteeIds {
				uIdSet[v] = struct{}{}
			}
			if detailRes.Total < int64(page)*UserIdsSize {
				break
			}
		}
	} else {
		stats, _, err := l.svcCtx.Dao.UserInvitationStatsDao().List(l.ctx, db.InviteStatInviter(inviterId))
		if err != nil {
			l.Errorf("UserInvitationStatsDao List err:%v", err)
			return nil, err
		}
		for _, v := range stats {
			uIdSet[v.InviteeId] = struct{}{}
		}
	}
	l.Infof("getUIdToInviterDetailMap uIdSet length:%d", len(uIdSet))
	//统计的是该邀请人的所有被邀请用户的数据 todo: 性能影响？
	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	//获取每个用户每种货币的下注和充值金额
	mapperFunc := l.getUserCashItemMapFunc(uIdSet, currencies)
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
	uIdToDetail, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.GetCtx()), mr.WithWorkers(CONCURRNT_WORKER_SIZE))
	return uIdToDetail, err
}

func (l *GetInvitePromotionReportDetailListLogic) getAllUserIdsRelatedInvitee(in *promotion.GetInvitePromotionReportDetailListRequest, page int64) (RelationDetailRes, error) {
	detailResp, err := users.NewUsersClient(l.svcCtx.UsersCli.Conn()).ListInvitationDetail(l.ctx, &users.ListInvitationDetailRequest{
		InviterId: in.InviterId,
		StartTime: in.StartTimeStamp,
		EndTime:   in.EndTimeStamp,
		Invitees:  in.InviteeIds,
		Pagination: &users.Pagination{
			Page:     page,
			PageSize: UserIdsSize,
		},
	})
	if err != nil || detailResp.BaseResp.Code != svcErr.Success {
		l.Errorf("getUserIdsRelatedInviteeForRegisterUser err:%+v response:%+v", err, detailResp)
		return RelationDetailRes{}, err
	}

	return RelationDetailRes{InviteeIds: detailResp.InviteeIds, InviterId: detailResp.InviterId, AgentId: detailResp.AgentId, Total: detailResp.Pagination.Total}, nil
}

func (l *GetInvitePromotionReportDetailListLogic) getUserCashItemMapFunc(uIdSet map[int64]struct{}, currencies []string) func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {

	return func(uid int64, writer mr.Writer[map[int64]map[string]CashItem], cancel func(error)) {
		m := make(map[int64]map[string]CashItem, len(uIdSet))

		funcs := make([]func() error, 0)
		for _, currency := range currencies {
			funcs = append(funcs, func() error {
				sum, err := getUserBetSum(l, uid, currency)
				if err != nil {
					l.Errorf("GetUserInvitationStats getUserBetSum:%d:%s, err:%v", uid, currency, err)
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
					l.Errorf("GetUserInvitationStats getUserTopUpSum:%d:%s, err:%v", uid, currency, err)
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

func getTotalCashItem(currencies []string, uIdToDetail map[int64]*promotion.InvitePromotionReportDetail) ([]*promotion.CashItem, []*promotion.CashItem) {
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

	for _, v := range uIdToDetail {
		for i, item := range v.BetList {
			totalBetCashItems[i].Amount += item.Amount
		}
		for i, item := range v.TopUpList {
			totalTopUpCashItems[i].Amount += item.Amount
		}
	}

	return totalBetCashItems, totalTopUpCashItems
}
