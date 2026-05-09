package logic

import (
	"context"

	activity "git.168tzi.com/cash/common/protocol/bonus"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/db"
	"git.168tzi.com/cash/promotion/dao/model"
	"git.168tzi.com/cash/promotion/internal/base"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/internal/types"
	"git.168tzi.com/cash/promotion/promEnum"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/mr"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetCompanyActivityBaseInfoLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func (l *GetCompanyActivityBaseInfoLogic) GetCtx() context.Context {
	return l.ctx
}

func (l *GetCompanyActivityBaseInfoLogic) GetSvcCtx() *svc.ServiceContext {
	return l.svcCtx
}

func NewGetCompanyActivityBaseInfoLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetCompanyActivityBaseInfoLogic {
	return &GetCompanyActivityBaseInfoLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetCompanyActivityBaseInfoLogic) GetCompanyActivityBaseInfo(in *promotion.GetCompanyActivityBaseInfoRequest) (*promotion.GetCompanyActivityBaseInfoResponse, error) {
	res := &promotion.GetCompanyActivityBaseInfoResponse{BaseResp: successResp()}
	allActivity, err := activity.NewActivityClient(l.svcCtx.ActivityCli.Conn()).ListAllActivity(l.ctx, &activity.ListRequest{CompanyId: in.CompanyId})
	if err != nil {
		l.Errorf("GetCompanyActivityBaseInfo error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
		return res, nil
	}
	if allActivity.BaseResp != nil && allActivity.BaseResp.Code != svcErr.Success {
		l.Errorf("GetCompanyActivityBaseInfo error: %+v", allActivity.BaseResp)
		res.BaseResp = packageBaseResponse(allActivity.BaseResp.Code, allActivity.BaseResp.Message)
		return res, nil
	}

	activities, resp := GetActivityDetailInfo(l, allActivity.Items, in.CompanyId, in.Language)
	if resp != nil {
		l.Errorf("GetCompanyActivityBaseInfo error: %+v", resp)
		res.BaseResp = resp
		return res, nil
	}

	promotions, _, err := l.svcCtx.Dao.PromotionDao().List(l.ctx, db.PromotionCompanyScope(in.CompanyId), db.UnScoped())
	if err != nil {
		l.Errorf("GetCompanyActivityBaseInfo error: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	activities = append(activities, PromotionListToActivityList(promotions, in.Language)...)
	res.BaseInfo = activities

	return res, nil
}

func GetActivityDetailInfo(l types.Logic, items []*activity.BaseInfo, companyId int64, language string) ([]*promotion.ActivityBaseInfo, *promotion.BaseResponse) {
	activities := make([]*promotion.ActivityBaseInfo, 0, len(items))
	interestIds := make([]int64, 0)
	taskIds := make([]int64, 0)
	interestMap := make(map[int64]*activity.BaseInfo)
	taskMap := make(map[int64]*activity.BaseInfo)

	for _, item := range items {
		if item.TaskType == 0 {
			interestIds = append(interestIds, item.Id)
			interestMap[item.Id] = item
		} else {
			taskIds = append(taskIds, item.ConfigId)
			taskMap[item.ConfigId] = item
		}
	}

	var (
		interestResp = &activity.ListBaoDetailResponse{
			BaseResp: &activity.BaseResponse{Code: svcErr.Success},
		}
		taskResp = &activity.ListTaskDetailResponse{
			BaseResp: &activity.BaseResponse{Code: svcErr.Success},
		}
		err error
	)
	logx.WithContext(l.GetCtx()).Infof("GetActivityDetailInfo task req param, items:%+v, c:%v,l:%v ", items, companyId, language)
	err = mr.Finish(
		func() error {
			if len(interestIds) == 0 {
				return nil
			}
			interestResp, err = activity.NewActivityClient(l.GetSvcCtx().ActivityCli.Conn()).QueryBaoDetailById(l.GetCtx(), &activity.ListByIdsRequest{
				CompanyId: companyId,
				Ids:       interestIds,
			})
			if err != nil {
				logx.WithContext(l.GetCtx()).Errorf("QueryBaoDetailById error: %v", err)
				return err
			}
			logx.WithContext(l.GetCtx()).Infof("QueryBaoDetailById resp: %+v", interestResp)
			return err
		},
		func() error {
			if len(taskIds) == 0 {
				return nil
			}
			taskResp, err = activity.NewActivityClient(l.GetSvcCtx().ActivityCli.Conn()).QueryTaskDetailById(l.GetCtx(), &activity.ListByIdsRequest{
				CompanyId: companyId,
				Ids:       taskIds,
			})
			if err != nil {
				logx.WithContext(l.GetCtx()).Errorf("QueryTaskDetailById error: %v", err)
				return err
			}
			logx.WithContext(l.GetCtx()).Errorf("QueryTaskDetailById resp: %+v", taskResp)
			return err
		})

	if err != nil {
		return nil, packageBaseResponse(svcErr.SvcErrorRpcService, svcErr.ErrorRpcServiceTxt)
	}
	logx.WithContext(l.GetCtx()).Infof("GetActivityDetailInfo task resp: %+v", taskResp)
	if taskResp.BaseResp.Code != svcErr.Success {
		return nil, packageBaseResponse(taskResp.BaseResp.Code, taskResp.BaseResp.Message)
	}
	if interestResp.BaseResp.Code != svcErr.Success {
		return nil, packageBaseResponse(interestResp.BaseResp.Code, interestResp.BaseResp.Message)
	}
	for _, item := range interestResp.Detail {
		activities = append(activities, &promotion.ActivityBaseInfo{
			Id:            item.Id,
			PromotionId:   item.Id,
			TypeTitle:     GetActivityTypeByLanguage(interestMap[item.Id].TaskType, language),
			Title:         GetActivityTypeByLanguage(interestMap[item.Id].TaskType, language),
			ActivityName:  GetActivityTypeByLanguage(interestMap[item.Id].TaskType, language),
			Currency:      []string{item.Currency},
			AnnualRate:    item.AnnualRate,
			ActivityType:  0 + 100,
			TransactionId: interestMap[item.Id].TransactionId,
		})
	}
	for _, item := range taskResp.Detail {
		activities = append(activities, &promotion.ActivityBaseInfo{
			Id:            item.Id,
			PromotionId:   item.Id,
			TypeTitle:     GetActivityTypeByLanguage(taskMap[item.Id].TaskType, language),
			Title:         GetActivityTaskTitleByLanguage(taskMap[item.Id].SubTaskType, language),
			ActivityName:  GetActivityTypeByLanguage(taskMap[item.Id].TaskType, language),
			Currency:      []string{item.Currency},
			ActivityType:  taskMap[item.Id].TaskType + 100,
			TransactionId: taskMap[item.Id].TransactionId,
		})
	}

	return activities, nil
}

func PromotionListToActivityList(proms []model.Promotion, language string) []*promotion.ActivityBaseInfo {
	activities := make([]*promotion.ActivityBaseInfo, 0, len(proms))
	for _, prom := range proms {
		activities = append(activities, PromotionToActivity(&prom, language))
	}

	return activities
}

func PromotionToActivity(prom *model.Promotion, language string) *promotion.ActivityBaseInfo {
	title := GetPromotionTitleByLanguage(prom.Extra.Data(), language)
	if title == promEnum.Unknown || len(title) == 0 {
		title = prom.Title
	}
	return &promotion.ActivityBaseInfo{
		PromotionId:  prom.Id,
		TypeTitle:    GetPromotionTypeByLanguage(language),
		ActivityName: GetPromotionTypeTitleByLanguage(promotion.PromotionType(prom.Key), language),
		Title:        title,
		Currency:     prom.CurrencyCode,
		ActivityType: prom.Key,
	}
}

func GetPromotionTypeTitleByLanguage(key promotion.PromotionType, language string) string {
	if keyMap, ok := base.LanguageInfo.PromotionTypeTitleMap[GetPromotionKeyString(key)]; ok {
		if v, ok := keyMap[language]; ok {
			return v
		}
	}
	return promEnum.Unknown
}

func GetPromotionTypeByLanguage(language string) string {
	if v, ok := base.LanguageInfo.PromotionTypeMap[language]; ok {
		return v
	}

	return promEnum.Unknown
}

func GetPromotionTitleByLanguage(extra model.PromotionExtra, language string) string {
	if v, ok := extra.Contents[language]; ok {
		return v.Title
	}

	return promEnum.Unknown
}

func GetActivityTypeByLanguage(key int32, language string) string {
	if keyMap, ok := base.LanguageInfo.ActivityTypeTitleMap[GetActivityTypeKey(key)]; ok {
		if v, ok := keyMap[language]; ok {
			return v
		}
	}

	return promEnum.Unknown
}

func GetActivityTaskTitleByLanguage(key int32, language string) string {
	if keyMap, ok := base.LanguageInfo.ActivityTaskTitleMap[GetActivityTaskKey(key)]; ok {
		if v, ok := keyMap[language]; ok {
			return v
		}
	}

	return promEnum.Unknown
}

func GetPromotionKeyString(key promotion.PromotionType) string {
	switch key {
	case promotion.PromotionType_PromotionTypeDeposit:
		return promEnum.PromotionTypeDeposit
	case promotion.PromotionType_PromotionTypeFirstDeposit:
		return promEnum.PromotionTypeFirstDeposit
	case promotion.PromotionType_PromotionTypeRegister:
		return promEnum.PromotionTypeRegister
	case promotion.PromotionType_PromotionTypeInvite:
		return promEnum.PromotionTypeInvite
	case promotion.PromotionType_PromotionTypeLuckyWheel:
		return promEnum.PromotionTypeLuckyWheel
	case promotion.PromotionType_PromotionTypeExternal:
		return promEnum.PromotionTypeExternal
	case promotion.PromotionType_PromotionTypeSignIn:
		return promEnum.PromotionTypeSignIn
	case promotion.PromotionType_PromotionTypeBulkRewards:
		return promEnum.PromotionTypeBulkRewards
	default:
		return promEnum.Unknown
	}
}

func GetActivityTypeKey(key int32) string {
	switch key { // 0：利息宝 1：新手任务 2：每日任务 3：每周任务 4：神秘人物 5：宝箱任务
	case 0:
		return promEnum.ActivityTypeInterestTreasure
	case 1:
		return promEnum.ActivityTypeNewUserTasks
	case 2:
		return promEnum.ActivityTypeDailyTasks
	case 3:
		return promEnum.ActivityTypeWeeklyTasks
	case 4:
		return promEnum.ActivityTypeMysteriousCharacter
	case 5:
		return promEnum.ActivityTypeTreasureChestTasks
	default:
		return promEnum.Unknown
	}
}

func GetActivityTaskKey(key int32) string {
	//0：累计充值，1：单笔充值，2：累计有效投注，3：单局有效投注，4：单局盈利，5：单局亏损，6：累计盈利，7：累计亏损，8：邀请好友，99：神秘大奖
	//100：注册账号，101：注册首存，102：首次下载安装并登录APP，103：首次绑定银行卡，104：首次绑定数字货币，105：添加提现账户，106：设置取款密码，107：首次提现，108：设置生日，109：设置头像，110：设置密保，111：保存桌面快捷方式，112：设置Google验证器，113：添加任意社交账号，114：短信验证，115：邮箱验证，116：绑定第三方快捷登录，117：首次绑定三方钱包，118：保存网址，119：保存官方邮箱
	switch key {
	// ===== 条件类 =====
	case 0:
		return promEnum.ActivityTaskCumulativeDeposit
	case 1:
		return promEnum.ActivityTaskSingleDeposit
	case 2:
		return promEnum.ActivityTaskCumulativeValidBets
	case 3:
		return promEnum.ActivityTaskSingleRoundValidBet
	case 4:
		return promEnum.ActivityTaskSingleRoundProfit
	case 5:
		return promEnum.ActivityTaskSingleRoundLoss
	case 6:
		return promEnum.ActivityTaskCumulativeProfit
	case 7:
		return promEnum.ActivityTaskCumulativeLoss
	case 8:
		return promEnum.ActivityTaskInviteFriends
	case 99:
		return promEnum.ActivityTaskMysteryGrandPrize

	// ===== 行为 / 任务类 =====
	case 100:
		return promEnum.ActivityTaskRegisterAccount
	case 101:
		return promEnum.ActivityTaskRegisterAndFirstDeposit
	case 102:
		return promEnum.ActivityTaskFirstAppInstallAndLogin
	case 103:
		return promEnum.ActivityTaskFirstBindBankCard
	case 104:
		return promEnum.ActivityTaskFirstBindCrypto
	case 105:
		return promEnum.ActivityTaskAddWithdrawalAccount
	case 106:
		return promEnum.ActivityTaskSetWithdrawalPassword
	case 107:
		return promEnum.ActivityTaskFirstWithdrawal
	case 108:
		return promEnum.ActivityTaskSetBirthday
	case 109:
		return promEnum.ActivityTaskSetAvatar
	case 110:
		return promEnum.ActivityTaskSetSecurityQuestions
	case 111:
		return promEnum.ActivityTaskSaveDesktopShortcut
	case 112:
		return promEnum.ActivityTaskSetGoogleAuthenticator
	case 113:
		return promEnum.ActivityTaskAddSocialMediaAccount
	case 114:
		return promEnum.ActivityTaskSMSVerification
	case 115:
		return promEnum.ActivityTaskEmailVerification
	case 116:
		return promEnum.ActivityTaskBindThirdPartyQuickLogin
	case 117:
		return promEnum.ActivityTaskFirstBindThirdPartyWallet
	case 118:
		return promEnum.ActivityTaskSaveWebsiteURL
	case 119:
		return promEnum.ActivityTaskSaveOfficialEmail
	default:
		return promEnum.Unknown
	}
}
