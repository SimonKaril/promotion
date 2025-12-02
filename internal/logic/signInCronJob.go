package logic

import (
	"context"
	"fmt"
	"git.168tzi.com/cash/common/protocol/cashFlow"
	"git.168tzi.com/cash/common/protocol/games"
	"git.168tzi.com/cash/common/protocol/users"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/common/utils"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/instrument"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	putils "git.168tzi.com/cash/promotion/utils"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/mr"
	"google.golang.org/protobuf/proto"
	"gorm.io/datatypes"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	signInTaskDepositSize          = 100
	signInTaskBetSize              = 100
	signInTaskConcurrentWorkerSize = 10
	batchSize                      = 500
)

type SignInCronJob struct {
	svcCtx *svc.ServiceContext
}

type GenerateReward struct {
	Record             *model.UserSignInRecord
	CurrencyConditions []*model.SignInConditionCurrency
	ConditionIdToCond  map[int64]*model.SignInPromotionCondition
}

type QueryTask struct {
	CompanyId int64
	Prom      *model.SignInPromotion
	UserId    int64
	StartDate string
	EndDate   string
	Currency  []string
	Deposit   bool
	Bet       bool
}

type RpcQueryTask struct {
	UserIds   []int64
	StartDate string
	EndDate   string
	Timezone  string
	Currency  []string
}

type QueryTaskResult struct {
	DepositTaskData map[int64]*cashFlow.UserDailyDepositStat
	BetTaskData     map[int64]*games.UserDailyBetStat
	Success         bool
}

type ConditionMeet struct {
	BetCount     int32
	DepositCount int32
}

func NewSignInCronJob(svcCtx *svc.ServiceContext) *SignInCronJob {
	return &SignInCronJob{
		svcCtx: svcCtx,
	}
}

func (l *SignInCronJob) Execute(ctx context.Context, records []*model.UserSignInRecord, debug bool) {
	logx.WithContext(ctx).Infof("SignInTask execute begin: %+v", records)
	userIdToPromId := make(map[int64]int64)
	promIdSet := make(map[int64]struct{})
	companyIdSet := make(map[int64]struct{})
	for _, record := range records {
		userIdToPromId[record.ID] = record.UserID
		promIdSet[record.PromotionID] = struct{}{}
		companyIdSet[record.CompanyID] = struct{}{}
	}
	promIds := utils.SetToSlice(promIdSet)
	proms, _, err := l.svcCtx.Dao.SignInPromotionDao().List(ctx, db.Where("promotion_id IN (?)", promIds), db.UnScoped())
	if err != nil {
		return
	}
	if len(proms) == 0 {
		logx.WithContext(ctx).Infof("SignInTask no promotion found %+v", promIds)
		return
	}
	promIdToProm := make(map[int64]*model.SignInPromotion)
	for _, prom := range proms {
		prom := prom
		promIdToProm[prom.PromotionId] = &prom
	}
	//获取公司时区
	companyIdToTimezone := make(map[int64]*time.Location)
	if !debug {
		userClient := users.NewUsersClient(l.svcCtx.UsersCli.Conn())
		userList, err := userClient.ListUserWithExtra(ctx, &users.ListUserWithExtraRequest{
			UserId: utils.SetToSlice(companyIdSet),
		})
		if err != nil || userList.BaseResp.Code != svcErr.Success {
			logx.WithContext(ctx).Errorf("SignInTask list user error: %v resp: %v", err, userList.BaseResp)
			return
		}
		for _, u := range userList.UserList {
			if _, ok := companyIdToTimezone[u.User.CompanyId]; !ok {
				loc := time.UTC
				if l, err := time.LoadLocation(u.CompanyExtra.Timezone); err == nil {
					loc = l
				}
				companyIdToTimezone[u.User.CompanyId] = loc
			}
		}
	} else {
		companyIdToTimezone[1] = time.UTC
	}

	logx.WithContext(ctx).Infof("getNotAwardCurCondIdMap start, records:%+v", records)
	logx.WithContext(ctx).Infof("getNotAwardCurCondIdMap start, companyIdToTimezone:%+v", companyIdToTimezone)
	logx.WithContext(ctx).Infof("getNotAwardCurCondIdMap start, promIdToProm:%+v", promIdToProm)
	recIdToCurCondIdMap := getNotAwardCurCondIdMap(ctx, records, promIdToProm)
	// 生成 记录列表 和 待查询任务列表
	queryTasks, generateRewards, needUpdateRecord, err := l.getGenerateRewardAndQueryTasks(ctx, records, companyIdToTimezone, promIdToProm, recIdToCurCondIdMap)
	if err != nil {
		logx.WithContext(ctx).Errorf("SignInTask get generate reward and query error: %v", err)
		return
	}
	// 分类查询任务
	queryTaskDepositMap, queryTaskBetMap := GroupByDepositAndBet(ctx, queryTasks, companyIdToTimezone)
	var depositDailyStat map[int64]*cashFlow.UserDailyDepositStat
	var betDailyStat map[int64]*games.UserDailyBetStat
	if !debug {
		if len(queryTaskDepositMap) > 0 {
			depositDailyStat = l.getUserDailyDepositStat(ctx, queryTaskDepositMap)
		}
		if len(queryTaskBetMap) > 0 {
			betDailyStat = l.getUserDailyBetStat(ctx, queryTaskBetMap)
		}
	} else {
		depositDailyStat = testGetUserDeposit()
		betDailyStat = testGetUserGameBet()
	}
	// 计算每个用户任务的完成情况
	for _, rec := range records {
		if depositDailyStat[rec.UserID] == nil && betDailyStat[rec.UserID] == nil {
			continue
		}
		// 只要有这个用户的 充值/投注 stat，就可以判断该用户此周期已结束运算并且活动需要完成任务，可以把record移除 待处理 队列 && 同时生成 待领取奖励列表
		rec.AwardGenerated = promEnum.SignInAwardProcessed
		reward := validUserDepositTaskStatus(ctx, rec, promIdToProm[rec.PromotionID], depositDailyStat[rec.UserID], betDailyStat[rec.UserID], recIdToCurCondIdMap)
		if reward != nil {
			generateRewards = append(generateRewards, reward)
		}
	}
	// 生成记录 && 更新reward
	_ = l.batchInsertRecord(ctx, generateRewards, promIdToProm, needUpdateRecord)
	// 查找已存在的reward如果已超出待领取时间，则更新为已失效
	err = l.svcCtx.Dao.SignInRewardDao().UpdateColumn(ctx, "award_status", promotion.SignInAwardStatus_SignInAwardStatusExpired, db.Where("expire_time <= ?", time.Now().UnixMilli()), db.Where("expire_time != ?", 0), db.Where("award_status = ?", promotion.SignInAwardStatus_SignInAwardStatusWaitCollect))
	if err != nil {
		logx.WithContext(ctx).Errorf("SignInTask SignInRewardDao().UpdateColumn error: %v", err)
		return
	}
}

func startOfDayInLocation(ms int64, loc *time.Location) time.Time {
	t := time.UnixMilli(ms).In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

func getNotAwardCurCondIdMap(ctx context.Context, records []*model.UserSignInRecord, promIdToProm map[int64]*model.SignInPromotion) map[int64]map[int64]struct{} {
	// 找到目前还未 生成过奖励 的currencyConditionId
	recIdToCurCondIdMap := make(map[int64]map[int64]struct{})
	for _, rec := range records {
		currencyConditionIds := make([]int64, 0)
		prom, ok := promIdToProm[rec.PromotionID]
		if !ok {
			continue
		}
		for _, cond := range prom.SignInPromotionConditionList {
			for _, cur := range cond.CurrencyAmountInfoList {
				currencyConditionIds = append(currencyConditionIds, cur.Id)
			}
		}
		currencyConditionIds = utils.Difference(currencyConditionIds, rec.Extra.Data().CurrencyConditionIds)
		curConditionIdMap := utils.UniqueSet(currencyConditionIds)
		recIdToCurCondIdMap[rec.ID] = curConditionIdMap
	}

	logx.WithContext(ctx).Infof("getNotAwardCurCondIdMap end, recIdToCurCondIdMap: %+v", recIdToCurCondIdMap)
	return recIdToCurCondIdMap
}

func (l *SignInCronJob) getGenerateRewardAndQueryTasks(ctx context.Context, records []*model.UserSignInRecord, companyIdToTimezone map[int64]*time.Location, promIdToProm map[int64]*model.SignInPromotion, recIdToCurCondIdMap map[int64]map[int64]struct{}) ([]*QueryTask, []*GenerateReward, []*model.UserSignInRecord, error) {
	needGenerateRewards := make([]*GenerateReward, 0)
	needQueryTasks := make([]*QueryTask, 0)
	needUpdateRecord := make([]*model.UserSignInRecord, 0)

	for _, rec := range records {
		rec := rec
		prom := promIdToProm[rec.PromotionID]
		subDay := putils.CalculateTimeDayDifference(rec.CreateTime, time.Now().UnixMilli(), companyIdToTimezone[rec.CompanyID].String())
		if int32(subDay) > prom.Extra.Data().SignInPeriod && !l.svcCtx.Config.Cronjob.SignInFastGenerate {
			rec.AwardGenerated = promEnum.SignInAwardProcessed
			needUpdateRecord = append(needUpdateRecord, rec)
			continue
		}
		if int32(subDay) < prom.Extra.Data().SignInPeriod {
			//当前签到周期还没结束就略过
			continue
		}
		// 如果是手动签到只要签到任务完成所有的condition都可能已完成
		if prom.Extra.Data().ManualSignIn {
			if int64(prom.Extra.Data().SignInPeriod) > rec.SignDays { //如果没满足签到条件并且无法在满足，则直接置为已完成
				if subDay+1-int(rec.SignDays) >= 2 { //subDay+1表示是签到第几天了，rec.SignDays表示已签到了几天，相减表示跨天了，如果跨两天表示周期断了不是连续签到了
					rec.AwardGenerated = promEnum.SignInAwardProcessed
					needUpdateRecord = append(needUpdateRecord, rec)
				}
				continue
			} else if int64(prom.Extra.Data().SignInPeriod) < rec.SignDays {
				//如果 签到天数没有满足签到周期
				continue
			}
			reward, task := l.getManualSignInQueryAndGenerateData(ctx, rec, prom, recIdToCurCondIdMap[rec.ID], companyIdToTimezone[rec.CompanyID])
			if reward != nil {
				rec.AwardGenerated = promEnum.SignInAwardGenerated
				needGenerateRewards = append(needGenerateRewards, reward)
			}
			if task != nil {
				needQueryTasks = append(needQueryTasks, task)
			}
		} else if !prom.Extra.Data().ManualSignIn { // 如果是非手动签到，只需要统计周期结束时的condition
			task := l.getNotManualSignInQueryAndGenerateData(ctx, rec, prom, companyIdToTimezone[rec.CompanyID])
			if task != nil {
				needQueryTasks = append(needQueryTasks, task)
			}
		}
	}
	logx.WithContext(ctx).Infof("getGenerateRewardAndQueryTasks end, needQueryTasks:%+v, needGenerateRewards: %+v, needUpdateRecord: %+v", needQueryTasks, needGenerateRewards, needUpdateRecord)
	return needQueryTasks, needGenerateRewards, needUpdateRecord, nil
}

func (l *SignInCronJob) getManualSignInQueryAndGenerateData(ctx context.Context, rec *model.UserSignInRecord, prom *model.SignInPromotion, curConditionIdMap map[int64]struct{}, timezone *time.Location) (*GenerateReward, *QueryTask) {
	start := startOfDayInLocation(rec.CreateTime, timezone)

	generateReward := &GenerateReward{
		Record:             rec,
		CurrencyConditions: make([]*model.SignInConditionCurrency, 0, 1),
		ConditionIdToCond:  make(map[int64]*model.SignInPromotionCondition),
	}
	curToCurrencyConditionMap := make(map[string]*model.SignInConditionCurrency)
	queryTask := &QueryTask{}

	needQueryDeposit := false
	for _, cond := range prom.SignInPromotionConditionList {
		cond := cond
		for _, cur := range cond.CurrencyAmountInfoList {
			curCond := cur
			if _, ok := curConditionIdMap[curCond.Id]; !ok { //如果已经生成过奖励则不需要再次生成
				continue
			}
			//只要有一个需要query，所有的cond都需要query，这里只需要query最大的，因为是否query是根据活动来的，如果不需要query则不要完成 充值/下注任务可以直接生成奖励
			if !curCond.TotalAmountRequire.Equal(decimal.Zero) || !curCond.AmountRequire.Equal(decimal.Zero) || !curCond.TotalFlowAmountRequire.Equal(decimal.Zero) {
				needQueryDeposit = true
				break
			}
			// 没生成过奖励的并且满足条件的需要生成
			if lastCurCond, ok := curToCurrencyConditionMap[curCond.Currency]; ok {
				if lastCurCond.PromotionStable.GreaterThanOrEqual(curCond.PromotionStable) {
					continue
				}
				delete(generateReward.ConditionIdToCond, lastCurCond.ConditionId)
			}
			curToCurrencyConditionMap[curCond.Currency] = &curCond
			generateReward.ConditionIdToCond[curCond.ConditionId] = &cond
		}
		if needQueryDeposit {
			break
		}
	}
	if needQueryDeposit {
		// 一个周期内只需要统计一个用户的最大 任务天数 的数据，其他的可以从这些数据里取
		sort.Slice(prom.SignInPromotionConditionList, func(i, j int) bool {
			return prom.SignInPromotionConditionList[i].TotalAmountRequireDateRangeLimit > prom.SignInPromotionConditionList[j].TotalAmountRequireDateRangeLimit
		})
		end := start.AddDate(0, 0, int(prom.Extra.Data().SignInPeriod-1))
		if end.UnixMilli() == startOfDayInLocation(time.Now().UnixMilli(), timezone).UnixMilli() && !l.svcCtx.Config.Cronjob.SignInFastGenerate {
			//不统计今天的
			end = end.AddDate(0, 0, -1)
		}
		currencyCondition := prom.SignInPromotionConditionList[0].CurrencyAmountInfoList[0]
		queryTask = &QueryTask{
			CompanyId: rec.CompanyID,
			Prom:      prom,
			UserId:    rec.UserID,
			StartDate: start.Format("2006-01-02"),
			EndDate:   end.Format("2006-01-02"),
			Currency:  prom.Promotion.CurrencyCode,
			Deposit:   !currencyCondition.TotalAmountRequire.Equal(decimal.Zero) || !currencyCondition.AmountRequire.Equal(decimal.Zero),
			Bet:       !currencyCondition.TotalFlowAmountRequire.Equal(decimal.Zero),
		}
		logx.WithContext(ctx).Infof("getManualSignInQueryAndGenerateData end, rec:%+v, queryTask:%+v", rec, queryTask)
		return nil, queryTask
	}

	for _, curCond := range curToCurrencyConditionMap {
		curCond := curCond
		generateReward.CurrencyConditions = append(generateReward.CurrencyConditions, curCond)
	}

	logx.WithContext(ctx).Infof("getManualSignInQueryAndGenerateData end, rec:%+v, generateReward:%+v", rec, generateReward)
	return generateReward, nil
}

func (l *SignInCronJob) getNotManualSignInQueryAndGenerateData(ctx context.Context, rec *model.UserSignInRecord, prom *model.SignInPromotion, timezone *time.Location) *QueryTask {
	start := startOfDayInLocation(rec.CreateTime, timezone)
	queryTask := &QueryTask{}
	// 一个周期内只需要统计一个用户的最大 任务天数 的数据，其他的可以从这些数据里取
	sort.Slice(prom.SignInPromotionConditionList, func(i, j int) bool {
		return prom.SignInPromotionConditionList[i].TotalAmountRequireDateRangeLimit > prom.SignInPromotionConditionList[j].TotalAmountRequireDateRangeLimit
	})
	end := start.AddDate(0, 0, int(prom.Extra.Data().SignInPeriod-1))
	if end.UnixMilli() == startOfDayInLocation(time.Now().UnixMilli(), timezone).UnixMilli() && !l.svcCtx.Config.Cronjob.SignInFastGenerate {
		//不统计今天的
		end = end.AddDate(0, 0, -1)
	}
	currencyCondition := prom.SignInPromotionConditionList[0].CurrencyAmountInfoList[0]
	queryTask = &QueryTask{
		CompanyId: rec.CompanyID,
		Prom:      prom,
		UserId:    rec.UserID,
		StartDate: start.Format("2006-01-02"),
		EndDate:   end.Format("2006-01-02"),
		Currency:  prom.Promotion.CurrencyCode,
		Deposit:   !currencyCondition.TotalAmountRequire.Equal(decimal.Zero) || !currencyCondition.AmountRequire.Equal(decimal.Zero),
		Bet:       !currencyCondition.TotalFlowAmountRequire.Equal(decimal.Zero),
	}
	logx.WithContext(ctx).Infof("getNotManualSignInQueryAndGenerateData end, rec:%+v, queryTask:%+v", rec, queryTask)

	return queryTask
}

func GroupByDepositAndBet(ctx context.Context, tasks []*QueryTask, companyIdToTimezone map[int64]*time.Location) (map[string][]*RpcQueryTask, map[string][]*RpcQueryTask) {
	groupA := make(map[string][]*QueryTask) // Deposit
	groupB := make(map[string][]*QueryTask) // Bet

	for _, t := range tasks {
		for _, c := range t.Currency {
			key := fmt.Sprintf("%s|%s|%s|%s", t.StartDate, t.EndDate, c, companyIdToTimezone[t.CompanyId].String())
			if t.Deposit {
				groupA[key] = append(groupA[key], t)
			}
			if t.Bet {
				groupB[key] = append(groupB[key], t)
			}
		}
	}

	f := func(groupA map[string][]*QueryTask) map[string][]*RpcQueryTask {
		group := make(map[string][]*RpcQueryTask)
		for k, t := range groupA {
			splits := strings.Split(k, "|")
			tasks := make([]*RpcQueryTask, 0, len(t))
			userIds := make([]int64, 0, len(t))
			for _, q := range t {
				userIds = append(userIds, q.UserId)
				if len(userIds) >= signInTaskDepositSize {
					tasks = append(tasks, &RpcQueryTask{
						UserIds:   append([]int64(nil), userIds...),
						StartDate: t[0].StartDate,
						EndDate:   t[0].EndDate,
						Currency:  []string{splits[2]},
						Timezone:  companyIdToTimezone[t[0].CompanyId].String(),
					})
					userIds = userIds[:0]
				}
			}
			if len(t) < signInTaskDepositSize {
				tasks = append(tasks, &RpcQueryTask{
					UserIds:   userIds,
					StartDate: t[0].StartDate,
					EndDate:   t[0].EndDate,
					Currency:  []string{splits[2]},
					Timezone:  companyIdToTimezone[t[0].CompanyId].String(),
				})
			}
			group[k] = tasks
		}
		return group
	}

	return f(groupA), f(groupB)
}

func (l *SignInCronJob) getUserDailyDepositStat(ctx context.Context, queryTaskDepositMap map[string][]*RpcQueryTask) map[int64]*cashFlow.UserDailyDepositStat {
	generateFunc := func(source chan<- *RpcQueryTask) {
		for _, tasks := range queryTaskDepositMap {
			for _, t := range tasks {
				source <- t
			}
		}
	}
	mapperFunc := func(item *RpcQueryTask, writer mr.Writer[QueryTaskResult], cancel func(error)) {
		cashFlowClient := cashFlow.NewCashFlowClient(l.svcCtx.CashFlowCli.Conn())
		depositStat, err := cashFlowClient.ListUsersDailyDepositStat(ctx, &cashFlow.ListUsersDailyDepositStatRequest{
			UserIds:    item.UserIds,
			StartDate:  item.StartDate,
			EndDate:    item.EndDate,
			Currencies: item.Currency,
			Timezone:   item.Timezone,
		})
		if err != nil || depositStat.BaseResp.Code != svcErr.Success {
			logx.WithContext(ctx).Errorf("SignInTask ListUsersDailyDepositStat error: %v resp: %v", err, depositStat.BaseResp)
			return
		}

		writer.Write(QueryTaskResult{
			DepositTaskData: depositStat.Data,
			Success:         true,
		})
	}

	reducerFunc := func(pipe <-chan QueryTaskResult, writer mr.Writer[QueryTaskResult], cancel func(error)) {
		result := QueryTaskResult{DepositTaskData: make(map[int64]*cashFlow.UserDailyDepositStat)}
		var mu sync.Mutex // 用于检测非预期并发访问
		for r := range pipe {
			for userId, stat := range r.DepositTaskData {
				if stat == nil {
					continue
				}
				// 用锁保护整个 reducer map，避免意外的多协程写入
				mu.Lock()
				if result.DepositTaskData[userId] == nil {
					result.DepositTaskData[userId] = &cashFlow.UserDailyDepositStat{
						UserId: userId,
						List:   make(map[string]*cashFlow.DailyCurrencyDepositStat),
					}
				}
				for currency, value := range stat.List {
					if value == nil {
						logx.WithContext(ctx).Errorf("nil value in userId=%d, currency=%s", userId, currency)
						continue
					}
					result.DepositTaskData[userId].List[currency] =
						proto.Clone(value).(*cashFlow.DailyCurrencyDepositStat)
				}
				mu.Unlock()
			}
		}

		for uid, data := range result.DepositTaskData {
			logx.WithContext(ctx).Debugf("[DEBUG] userId=%d -> currencies=%d", uid, len(data.List))
		}

		writer.Write(result)
	}
	result, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(signInTaskConcurrentWorkerSize))
	logx.WithContext(ctx).Infof("getUserDailyDepositStat end, queryTaskDepositMap:%+v, result.DepositTaskData:%+v", queryTaskDepositMap, result.DepositTaskData)
	return result.DepositTaskData
}

func (l *SignInCronJob) getUserDailyBetStat(ctx context.Context, queryTaskBetMap map[string][]*RpcQueryTask) map[int64]*games.UserDailyBetStat {
	generateFunc := func(source chan<- *RpcQueryTask) {
		for _, tasks := range queryTaskBetMap {
			for _, t := range tasks {
				source <- t
			}
		}
	}
	mapperFunc := func(item *RpcQueryTask, writer mr.Writer[QueryTaskResult], cancel func(error)) {
		gamesClient := games.NewGamesClient(l.svcCtx.GamesCli.Conn())
		betStat, err := gamesClient.ListUsersDailyBetStat(ctx, &games.ListUsersDailyBetStatRequest{
			UserIds:    item.UserIds,
			StartDate:  item.StartDate,
			EndDate:    item.EndDate,
			Currencies: item.Currency,
			Timezone:   item.Timezone,
		})
		if err != nil || betStat.BaseResp.Code != svcErr.Success {
			logx.WithContext(ctx).Errorf("SignInTask ListUsersDailyDepositStat error: %v resp: %v", err, betStat.BaseResp)
			return
		}

		writer.Write(QueryTaskResult{
			BetTaskData: betStat.Data,
			Success:     true,
		})
	}

	reducerFunc := func(pipe <-chan QueryTaskResult, writer mr.Writer[QueryTaskResult], cancel func(error)) {
		result := QueryTaskResult{BetTaskData: make(map[int64]*games.UserDailyBetStat)}
		var mu sync.Mutex // 用于检测非预期并发访问
		for r := range pipe {
			for userId, stat := range r.BetTaskData {
				if stat == nil {
					continue
				}
				// 用锁保护整个 reducer map，避免意外的多协程写入
				mu.Lock()
				if result.BetTaskData[userId] == nil {
					result.BetTaskData[userId] = &games.UserDailyBetStat{
						List: make(map[string]*games.UserDailyCurrencyBetStat),
					}
				}
				for currency, value := range stat.List {
					if value == nil {
						logx.WithContext(ctx).Errorf("nil value in userId=%d, currency=%s", userId, currency)
						continue
					}
					result.BetTaskData[userId].List[currency] =
						proto.Clone(value).(*games.UserDailyCurrencyBetStat)
				}
				mu.Unlock()
			}
		}

		for uid, data := range result.BetTaskData {
			logx.WithContext(ctx).Debugf("[DEBUG] userId=%d -> currencies=%d", uid, len(data.List))
		}

		writer.Write(result)
	}
	result, _ := mr.MapReduce(generateFunc, mapperFunc, reducerFunc, mr.WithContext(ctx), mr.WithWorkers(signInTaskConcurrentWorkerSize))
	logx.WithContext(ctx).Infof("getUserDailyDepositStat end, queryTaskBetMap:%+v, result.BetTaskData:%+v", queryTaskBetMap, result.BetTaskData)
	return result.BetTaskData
}

func validUserDepositTaskStatus(ctx context.Context, rec *model.UserSignInRecord, prom *model.SignInPromotion, userDailyDepositStat *cashFlow.UserDailyDepositStat, userDailyBetStat *games.UserDailyBetStat, recIdToCurCondIdMap map[int64]map[int64]struct{}) *GenerateReward {
	generateReward := &GenerateReward{
		Record:             rec,
		CurrencyConditions: make([]*model.SignInConditionCurrency, 0),
		ConditionIdToCond:  make(map[int64]*model.SignInPromotionCondition),
	}
	curToCurrencyConditionMap := make(map[string]*model.SignInConditionCurrency)

	for _, cond := range prom.SignInPromotionConditionList {
		days := cond.TotalAmountRequireDateRangeLimit
		curMeet := make(map[string]ConditionMeet)
		for _, curCond := range cond.CurrencyAmountInfoList {
			if v, ok := recIdToCurCondIdMap[rec.ID]; ok { //如果已经有了该奖励就直接跳过
				if _, ok := v[curCond.Id]; !ok {
					continue
				}
			}

			depositTotal := !curCond.TotalAmountRequire.Equal(decimal.Zero)
			depositMax := !curCond.AmountRequire.Equal(decimal.Zero)
			bet := !curCond.TotalFlowAmountRequire.Equal(decimal.Zero)
			var currencyDailyDepositStat *cashFlow.DailyCurrencyDepositStat
			var ok bool
			curMeet[curCond.Currency] = ConditionMeet{}
			if depositTotal || depositMax { //如果有要求
				if userDailyDepositStat == nil { //但是没充值则直接continue
					continue
				}
				currencyDailyDepositStat, ok = userDailyDepositStat.List[curCond.Currency]
				if !ok { //但是没此币种充值则直接continue
					continue
				}
				if depositTotal {
					for _, v := range currencyDailyDepositStat.List {
						totalDepositAmount, _ := decimal.NewFromString(v.TotalDepositAmount)
						if totalDepositAmount.GreaterThanOrEqual(curCond.TotalAmountRequire) {
							meet := curMeet[curCond.Currency]
							meet.DepositCount += 1
							curMeet[curCond.Currency] = meet
						}
					}
					if curMeet[curCond.Currency].DepositCount < days {
						continue
					}
				}

				if depositMax {
					for _, v := range currencyDailyDepositStat.List {
						maxDepositAmount, _ := decimal.NewFromString(v.MaxDepositAmount)
						if maxDepositAmount.GreaterThanOrEqual(curCond.AmountRequire) {
							meet := curMeet[curCond.Currency]
							meet.DepositCount += 1
							curMeet[curCond.Currency] = meet
						}
					}
					if curMeet[curCond.Currency].DepositCount < days {
						continue
					}
				}
			}

			if bet { //如果有要求
				if userDailyBetStat == nil { //但是没下注则直接continue
					continue
				}
				currencyDailyBetStat, ok := userDailyBetStat.List[curCond.Currency]
				if !ok { //但是没此币种下注则直接continue
					continue
				}
				for _, v := range currencyDailyBetStat.List {
					totalBetAmount, _ := decimal.NewFromString(v.TotalBetEffectiveAmount)
					if totalBetAmount.GreaterThanOrEqual(curCond.TotalFlowAmountRequire) {
						meet := curMeet[curCond.Currency]
						meet.BetCount += 1
						curMeet[curCond.Currency] = meet
					}
				}
				if curMeet[curCond.Currency].BetCount < days {
					continue
				}
			}

			curCond := curCond
			// 没生成过奖励的并且满足条件的需要生成
			if lastCurCond, ok := curToCurrencyConditionMap[curCond.Currency]; ok {
				if lastCurCond.PromotionStable.GreaterThanOrEqual(curCond.PromotionStable) {
					continue
				}
				delete(generateReward.ConditionIdToCond, lastCurCond.ConditionId)
			}
			curToCurrencyConditionMap[curCond.Currency] = &curCond
			generateReward.ConditionIdToCond[curCond.ConditionId] = &cond
		}
	}

	for _, curCond := range curToCurrencyConditionMap {
		curCond := curCond
		generateReward.CurrencyConditions = append(generateReward.CurrencyConditions, curCond)
	}

	if len(generateReward.CurrencyConditions) == 0 {
		logx.WithContext(ctx).Infof("validUserDepositTaskStatus end, rec:%+v, generateReward:nil", rec)
		return nil
	}
	rec.AwardGenerated = promEnum.SignInAwardGenerated
	logx.WithContext(ctx).Infof("validUserDepositTaskStatus end, rec:%+v, generateReward:%+v", rec, generateReward)
	return generateReward
}

func (l *SignInCronJob) batchInsertRecord(ctx context.Context, rewards []*GenerateReward, promIdToProm map[int64]*model.SignInPromotion, needUpdateRecord []*model.UserSignInRecord) error {
	logx.WithContext(ctx).Infof("batchInsertRecord start, rewards:%+v, needUpdateRecord:%+v", rewards, needUpdateRecord)
	if len(rewards) == 0 && len(needUpdateRecord) == 0 {
		return nil
	}
	userRewards := make([]*model.UserSignInReward, 0, len(rewards))
	userRecords := make([]*model.UserSignInRecord, 0, len(rewards))
	var extra model.UserSignInRecordExtra
	var conditionIds, currencyConditionIds []int64
	var rew *model.UserSignInRecord
	var prom *model.SignInPromotion
	var promExtra model.SignInPromotionExtra

	for _, reward := range rewards {
		if len(reward.CurrencyConditions) == 0 {
			continue
		}
		rew = reward.Record
		prom = promIdToProm[rew.PromotionID]
		promExtra = prom.Extra.Data()
		var title string
		for _, v := range prom.Promotion.Extra.Data().Contents {
			title += "|" + v.Title
		}

		for _, cond := range reward.CurrencyConditions {
			cond := cond
			conditionIds = append(conditionIds, cond.ConditionId)
			currencyConditionIds = append(currencyConditionIds, cond.Id)
			userReward := &model.UserSignInReward{
				TransactionID:       signInPromotionRewardTransactionKey(rew.UserID, rew.PromotionID),
				UserID:              rew.UserID,
				Currency:            cond.Currency,
				CompanyID:           rew.CompanyID,
				PromotionID:         rew.PromotionID,
				PromotionTitle:      title,
				Source:              promEnum.RewardSourcePromotion,
				Key:                 int8(prom.Promotion.Key),
				WaitCollectTime:     time.Now().UnixMilli(),
				ExpireTime:          time.Now().Add(time.Duration(promExtra.AvailableReceiptDayLimit) * time.Hour * 24).UnixMilli(),
				AwardStatus:         int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect),
				ConditionID:         cond.ConditionId,
				ConditionCurrencyID: cond.Id,
				Extra: datatypes.NewJSONType(model.UserSignInRewardExtra{
					ConditionCurrency:                *cond,
					TotalAmountRequireDateRangeLimit: reward.ConditionIdToCond[cond.ConditionId].TotalAmountRequireDateRangeLimit,
				}),
				CreateTime: time.Now().UnixMilli(),
				UpdateTime: time.Now().UnixMilli(),
			}
			if promExtra.AvailableReceiptDayLimit == 0 {
				userReward.ExpireTime = 0
			}
			userRewards = append(userRewards, userReward)
		}
		conditionIds = utils.UniqueSlice(conditionIds)

		extra = rew.Extra.Data()
		if extra.CurrencyConditionIds == nil {
			extra.CurrencyConditionIds = make([]int64, 0, len(reward.CurrencyConditions))
		}
		extra.CurrencyConditionIds = append(extra.CurrencyConditionIds, append([]int64(nil), currencyConditionIds...)...)
		rew.Extra = datatypes.NewJSONType(extra)

		conditionIds = conditionIds[:0]
		currencyConditionIds = currencyConditionIds[:0]
		rec := rew
		userRecords = append(userRecords, rec)
	}

	userRecords = append(userRecords, needUpdateRecord...)
	err := l.svcCtx.Dao.TransactionDao().TransactionWithSessionForward(ctx, []func() error{
		func() error {
			if len(userRecords) == 0 {
				return nil
			}
			err := l.svcCtx.Dao.SignInRecordDao().BatchSave(ctx, userRecords)
			if err != nil {
				logx.WithContext(ctx).Errorf("Batch save user records failed: %v", err)
			}
			return err
		},
		func() error {
			if len(userRewards) == 0 {
				return nil
			}
			err := l.svcCtx.Dao.SignInRewardDao().BatchCreate(ctx, userRewards)
			if err != nil {
				logx.WithContext(ctx).Errorf("Batch save user rewards failed: %v", err)
			}
			return err
		},
	})

	if err != nil {
		logx.WithContext(ctx).Errorf("batchInsertRecord failed: %v", err)
	}
	logx.WithContext(ctx).Infof("batchInsertRecord end, rewards:%+v, userRecords:%+v", userRewards, userRecords)
	return err
}

func signInPromotionRewardTransactionKey(userId, promotionId int64) string {
	return fmt.Sprintf("%d-%d-%d-%s", userId, promotionId, time.Now().UnixMilli(), instrument.RandString(6))
}

func testGetUserDeposit() map[int64]*cashFlow.UserDailyDepositStat {
	dailyDates := make([]string, 0, 4)
	for i := 1; i <= 4; i++ {
		dailyDates = append(dailyDates, time.Now().AddDate(0, 0, -i).Format("2006-01-02"))
	}

	return map[int64]*cashFlow.UserDailyDepositStat{
		1: {
			UserId: 1,
			List: map[string]*cashFlow.DailyCurrencyDepositStat{
				"CNY": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:          dailyDates[0],
							Currency:           "CNY",
							MaxDepositAmount:   "100",
							TotalDepositAmount: "1000",
						},
					},
				},
			},
		},
		2: {
			UserId: 2,
			List: map[string]*cashFlow.DailyCurrencyDepositStat{
				"CNY": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:        dailyDates[1],
							Currency:         "CNY",
							MaxDepositAmount: "100",
						},
						{
							DailyDate:        dailyDates[2],
							Currency:         "CNY",
							MaxDepositAmount: "100",
						},
					},
				},
				"USDT": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:          dailyDates[1],
							Currency:           "USDT",
							TotalDepositAmount: "1000",
						},
						{
							DailyDate:          dailyDates[2],
							Currency:           "USDT",
							TotalDepositAmount: "1000",
						},
					},
				},
			},
		},
		3: {
			UserId: 3,
			List: map[string]*cashFlow.DailyCurrencyDepositStat{
				"USDT": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:          dailyDates[0],
							Currency:           "USDT",
							MaxDepositAmount:   "101",
							TotalDepositAmount: "1001",
						},
						{
							DailyDate:          dailyDates[1],
							Currency:           "USDT",
							MaxDepositAmount:   "101",
							TotalDepositAmount: "1001",
						},
						{
							DailyDate:          dailyDates[2],
							Currency:           "USDT",
							MaxDepositAmount:   "101",
							TotalDepositAmount: "1001",
						},
						{
							DailyDate:          dailyDates[3],
							Currency:           "USDT",
							MaxDepositAmount:   "101",
							TotalDepositAmount: "1001",
						},
					},
				},
				"CNY": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:          dailyDates[0],
							Currency:           "CNY",
							TotalDepositAmount: "1001",
							MaxDepositAmount:   "101",
						},
						{
							DailyDate:          dailyDates[1],
							Currency:           "CNY",
							TotalDepositAmount: "1001",
							MaxDepositAmount:   "101",
						},
						{
							DailyDate:          dailyDates[2],
							Currency:           "CNY",
							TotalDepositAmount: "1001",
							MaxDepositAmount:   "101",
						},
						{
							DailyDate:          dailyDates[3],
							Currency:           "CNY",
							TotalDepositAmount: "1001",
							MaxDepositAmount:   "101",
						},
					},
				},
			},
		},
		4: {
			UserId: 4,
			List: map[string]*cashFlow.DailyCurrencyDepositStat{
				"CNY": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:        dailyDates[1],
							Currency:         "CNY",
							MaxDepositAmount: "100",
						},
						{
							DailyDate:        dailyDates[2],
							Currency:         "CNY",
							MaxDepositAmount: "100",
						},
					},
				},
			},
		},
		5: {
			UserId: 5,
			List: map[string]*cashFlow.DailyCurrencyDepositStat{
				"USDT": {
					List: []*cashFlow.DailyDepositStat{
						{
							DailyDate:        dailyDates[0],
							Currency:         "USDT",
							MaxDepositAmount: "101",
						},
						{
							DailyDate:        dailyDates[1],
							Currency:         "USDT",
							MaxDepositAmount: "101",
						},
						{
							DailyDate:        dailyDates[2],
							Currency:         "USDT",
							MaxDepositAmount: "101",
						},
						{
							DailyDate:        dailyDates[3],
							Currency:         "USDT",
							MaxDepositAmount: "101",
						},
					},
				},
			},
		},
	}
}

func testGetUserGameBet() map[int64]*games.UserDailyBetStat {
	dailyDates := make([]string, 0, 4)
	for i := 1; i <= 4; i++ {
		dailyDates = append(dailyDates, time.Now().AddDate(0, 0, -i).Format("2006-01-02"))
	}
	return map[int64]*games.UserDailyBetStat{
		1: {
			List: map[string]*games.UserDailyCurrencyBetStat{
				"USDT": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "1000",
						},
					},
				},
			},
		},
		2: {
			List: map[string]*games.UserDailyCurrencyBetStat{
				"USDT": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2000",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2000",
						},
					},
				},
				"CNY": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2000",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2000",
						},
					},
				},
			},
		},
		3: {
			List: map[string]*games.UserDailyCurrencyBetStat{
				"CNY": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[0],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
					},
				},
				"USDT": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[0],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
					},
				},
			},
		},
		4: {
			List: map[string]*games.UserDailyCurrencyBetStat{
				"CNY": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "CNY",
							TotalBetEffectiveAmount: "2001",
						},
					},
				},
			},
		},
		5: {
			List: map[string]*games.UserDailyCurrencyBetStat{
				"USDT": {
					List: []*games.DailyBetStat{
						{
							DailyDate:               dailyDates[0],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[1],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[2],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
						{
							DailyDate:               dailyDates[3],
							Currency:                "USDT",
							TotalBetEffectiveAmount: "2001",
						},
					},
				},
			},
		},
	}
}
