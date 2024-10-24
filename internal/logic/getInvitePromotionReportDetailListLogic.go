package logic

import (
	"context"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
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
	if in.InviterId < 0 || in.StartTimeStamp < in.EndTimeStamp {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}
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
	if in.Type == Achieve {
		scopes = append(scopes, db.InviteStatDisbursedScope(true))
	}
	scopes = append(scopes, db.DescOrder("invitee_register_time"))
	scopes = append(scopes, db.PaginationScope(pageTo(in.Pagination)))

	//找到这个邀请人的所有记录
	stats, total, err := l.svcCtx.Dao.UserInvitationStatsDao().PageList(l.ctx, scopes...)
	if err != nil {
		logx.Errorf("GetUserInvitationStats PageList err:%v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, err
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
	generateFunc := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}

	mapperFunc := func(uid int64, writer mr.Writer[*promotion.UserInfoFull], cancel func(error)) {
		user, err := getUserInfoFromUserId(l, uid)
		if err != nil {
			logx.Errorf("GetUserInvitationStats GetUserInfoFromUserId:%d, err:%v", uid, err)
			cancel(err)
			return
		}

		writer.Write(user)
	}
	reducerFunc := func(pipe <-chan *promotion.UserInfoFull, writer mr.Writer[map[int64]*promotion.UserInfoFull], cancel func(error)) {
		uidToUInfo := make(map[int64]*promotion.UserInfoFull)
		for v := range pipe {
			uidToUInfo[v.User.Id] = v
		}
		writer.Write(uidToUInfo)
	}
	//获取 用户的信息
	uidToUInfo, err := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(l.ctx), mr.WithWorkers(20))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	//获取currency
	currencies := uidToUInfo[stats[0].InviteeId].Currencies

	//获取 被邀请人下注的信息
	clear(uIdSet)
	for _, stat := range stats {
		if _, ok := uIdSet[stat.InviteeId]; !ok {
			uIdSet[stat.InviteeId] = struct{}{}
		}
	}

	generateFunc2 := func(source chan<- int64) {
		for uid := range uIdSet {
			source <- uid
		}
	}
	//获取每个用户每种货币的下注和充值金额
	mapperFunc2 := func(uid int64, writer mr.Writer[*sync.Map], cancel func(error)) {
		//m := make(map[int64][]CashItem, len(uIdSet))
		m := sync.Map{}
		funcs := make([]func() error, 0)
		for _, currency := range currencies {
			funcs = append(funcs, func() error {
				sum, err := getUserBetSum(l, uid, currency)
				if err != nil {
					logx.Errorf("GetUserInvitationStats getUserBetSum:%d:%s, err:%v", uid, currency, err)
					return err
				}
				err = storeCashItem(CashTypeBet, currency, sum, uid, &m)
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
				err = storeCashItem(CashTypeTopUp, currency, sum, uid, &m)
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
		writer.Write(&m)
	}
	//处理数据，按uid构建InvitePromotionReportDetail
	reducerFunc2 := func(pipe <-chan *sync.Map, writer mr.Writer[map[int64]*promotion.InvitePromotionReportDetail], cancel func(error)) {
		uidToDetail := make(map[int64]*promotion.InvitePromotionReportDetail)
		for cashItemMap := range pipe {
			cashItemMap := cashItemMap
			(*cashItemMap).Range(func(k, v interface{}) bool {
				uid := k.(int64)
				items := v.(*[]CashItem)
				for _, item := range *items {
					item := item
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
					if item.Type == CashTypeBet {
						uidToDetail[uid].BetList = append(uidToDetail[uid].BetList, pItem)
					} else {
						uidToDetail[uid].TopUpList = append(uidToDetail[uid].TopUpList, pItem)
					}
				}
				return true
			})
		}
		writer.Write(uidToDetail)
	}

	//获取 邀请人下注和充值 的情况
	uidToDetail, err := mr.MapReduce(generateFunc2, mapperFunc2, reducerFunc2, mr.WithContext(l.ctx), mr.WithWorkers(10))
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}

	finalResult := make([]*promotion.InvitePromotionReportDetail, 0)
	//组装数据, 按查询的顺序来
	for _, stat := range stats {
		stat := stat
		detail := uidToDetail[stat.InviteeId]
		detail.InviterUser = uidToUInfo[stat.InviterId].User
		if stat.AgentId > 0 {
			detail.AgentUser = uidToUInfo[stat.AgentId].User
		}
		detail.InviteeUser = uidToUInfo[stat.InviteeId].User
		detail.RegisterTime = stat.InviteeRegisterTime
		finalResult = append(finalResult, detail)
	}

	in.Pagination.Total = total
	res.Items = finalResult
	res.Pagination = in.Pagination
	res.BaseResp = successResp()

	return res, nil
}

func storeCashItem(typ, currency, betSum string, uid int64, m *sync.Map) error {
	betNum, err := decimal.NewFromString(betSum)
	if err != nil {
		logx.Errorf("storeCashItem NewFromString:%s, err:%v", betSum, err)
		return err
	}
	item := CashItem{
		Currency: currency,
		Amount:   betNum.IntPart(),
		Type:     typ,
	}
	if v, ok := m.Load(uid); ok {
		items := v.(*[]CashItem)
		*items = append(*items, item)
	} else {
		m.Store(uid, &[]CashItem{item})
	}

	return nil
}
