package logic

import (
	"context"
	"git.168tzi.com/cash/common/protocol/users"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dto"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/types/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateBulkRewardsPromotionLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateBulkRewardsPromotionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateBulkRewardsPromotionLogic {
	return &CreateBulkRewardsPromotionLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateBulkRewardsPromotionLogic) CreateBulkRewardsPromotion(in *promotion.CreateBulkRewardsPromotionRequest) (*promotion.CreateBulkRewardsPromotionResponse, error) {
	res := &promotion.CreateBulkRewardsPromotionResponse{BaseResp: successResp()}
	if resp := validateBulkRewardsCreate(in); resp != nil {
		res.BaseResp = resp
		return res, nil
	}

	prom, err := bulkRewardsPromotionFromCreate(in.Promotion)
	if err != nil {
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
		return res, nil
	}

	if in.EBulkRewardsConfig.DistributionGroup == promotion.BulkRewardsDistributionGroup_Pecified {
		if in.EBulkRewardsConfig.Award != nil && len(in.EBulkRewardsConfig.Award) > 0 {
			for _, award := range in.EBulkRewardsConfig.Award {
				if award != nil && award.Url != "" {
					resNumber, errs := GetExcelData(l.svcCtx.Config.S3Config.DownloadDomain + award.Url)
					if errs != nil {
						logx.WithContext(l.ctx).Errorf("GetExcelData failed, err:%v", errs)
						res.BaseResp = packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)
						return res, errs
					}
					var names []string
					for _, v := range resNumber {
						if len(v) > 0 {
							names = append(names, v[0])
						}
					}
					users.NewUsersClient(l.svcCtx.UsersCli.Conn()).GetUserInfoByUserId()
				}
			}
		}
	}

	ebulk := dto.BulkRewardsEBulkFromProto(in.EBulkRewardsConfig, 0, prom.CompanyId)
	if ebulk.CompanyId == 0 {
		ebulk.CompanyId = prom.CompanyId
	}
	if ebulk.Status == 0 {
		ebulk.Status = 1
	}
	ebulk.Id = 0
	ebulk.PromotionId = 0

	nums := in.EBulkRewardsConfig.GetNumbers()

	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(l.ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			return l.svcCtx.Dao.PromotionDao().Save(ctx, &prom)
		},
		func(ctx context.Context) error {
			ebulk.PromotionId = prom.Id
			return l.svcCtx.Dao.EBulkRewardsConfigDao().Create(ctx, ebulk)
		},
		func(ctx context.Context) error {
			if len(nums) == 0 {
				return nil
			}
			rows := dto.BulkRewardsNumbersFromProto(prom.Id, ebulk.CompanyId, nums)
			if len(rows) == 0 {
				return nil
			}
			return l.svcCtx.Dao.EBulkRewardsConfigNumbersDao().BatchCreate(ctx, rows)
		},
	})
	if err != nil {
		l.Errorf("CreateBulkRewardsPromotion tx err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	detail, err := l.svcCtx.Dao.EBulkRewardsConfigDao().GetWithDetails(l.ctx, ebulk.Id, 0)
	if err != nil {
		l.Errorf("CreateBulkRewardsPromotion GetWithDetails err: %v", err)
		res.BaseResp = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}

	res.Promotion = dto.PromotionDto(&detail.Promotion)
	res.EBulkRewardsConfig = dto.BulkRewardsEBulkConfigDto(detail, detail.Numbers)
	return res, nil
}
