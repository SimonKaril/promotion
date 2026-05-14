package logic

import (
	"context"

	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/dao/model"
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
	if resp := validateBulkRewardsCreate(in); resp != nil {
		return &promotion.CreateBulkRewardsPromotionResponse{BaseResp: resp}, nil
	}
	response, bankTypeList, _ := CheckAward(l.svcCtx, l.ctx, in.EBulkRewardsConfig)
	if response != nil {
		return &promotion.CreateBulkRewardsPromotionResponse{BaseResp: response}, nil
	}
	prom, err := bulkRewardsPromotionFromCreate(in.Promotion)
	if err != nil {
		return &promotion.CreateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorParam, svcErr.ErrorParamTxt)}, nil
	}
	in.Promotion.BankTypeList = bankTypeList
	ebulk := dto.BulkRewardsEBulkFromProto(in.EBulkRewardsConfig, 0, prom.CompanyId)
	if resp := FillEBulkAwardsBankTypeListIDs(l.ctx, l.svcCtx, prom.CompanyId, ebulk); resp != nil {
		return &promotion.CreateBulkRewardsPromotionResponse{BaseResp: resp}, nil
	}
	if ebulk.CompanyId == 0 {
		ebulk.CompanyId = prom.CompanyId
	}
	if ebulk.Status == 0 {
		ebulk.Status = 1
	}
	ebulk.Id = 0
	ebulk.PromotionId = 0

	err = l.svcCtx.Dao.TransactionDao().TransactionWithSessionForwardV2(l.ctx, []func(ctx context.Context) error{
		func(ctx context.Context) error {
			return l.svcCtx.Dao.PromotionDao().Save(ctx, &prom)
		},
		func(ctx context.Context) error {
			ebulk.PromotionId = prom.Id
			return l.svcCtx.Dao.EBulkRewardsConfigDao().Create(ctx, ebulk)
		},
		func(ctx context.Context) error {
			if in.EBulkRewardsConfig.Numbers != nil && len(in.EBulkRewardsConfig.Numbers) == 0 {
				return nil
			}
			return l.svcCtx.Dao.EBulkRewardsConfigNumbersDao().BatchCreate(ctx, dto.BulkRewardsNumbersFromProto(prom.Id, prom.CompanyId, in.EBulkRewardsConfig.Numbers))
		},
	})
	if err != nil {
		l.Errorf("CreateBulkRewardsPromotion tx err: %v", err)
		return &promotion.CreateBulkRewardsPromotionResponse{BaseResp: packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)}, nil
	}

	var numberRows []model.EBulkRewardsConfigNumbers
	if numsIn := in.EBulkRewardsConfig.GetNumbers(); numsIn != nil {
		if ns := dto.BulkRewardsNumbersFromProto(prom.Id, prom.CompanyId, numsIn); ns != nil {
			for _, p := range ns {
				if p != nil {
					numberRows = append(numberRows, *p)
				}
			}
		} else {
			numberRows = []model.EBulkRewardsConfigNumbers{}
		}
	}
	return &promotion.CreateBulkRewardsPromotionResponse{
		BaseResp:           successResp(),
		Promotion:          dto.PromotionDto(&prom),
		EBulkRewardsConfig: dto.BulkRewardsEBulkConfigDto(ebulk, numberRows, prom),
	}, nil
}
