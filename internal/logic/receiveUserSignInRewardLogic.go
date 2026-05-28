package logic

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"git.168tzi.com/cash/common/plugin/mq/broker"
	kafkaPlugin "git.168tzi.com/cash/common/plugin/mq/kafka"
	"git.168tzi.com/cash/common/svcErr"
	"git.168tzi.com/cash/promotion/internal/svc"
	"git.168tzi.com/cash/promotion/mq"
	"git.168tzi.com/cash/promotion/types/promotion"
	"github.com/zeromicro/go-zero/core/logx"
)

type ReceiveUserSignInRewardLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReceiveUserSignInRewardLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReceiveUserSignInRewardLogic {
	return &ReceiveUserSignInRewardLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReceiveUserSignInRewardLogic) ReceiveUserSignInReward(in *promotion.ReceiveUserSignInRewardRequest) (*promotion.BaseResponse, error) {
	res := successResp()
	reward, err := l.svcCtx.Dao.SignInRewardDao().Get(l.ctx, in.Id)
	if err != nil {
		res = packageBaseResponse(svcErr.SvcErrorMysql, svcErr.ErrorMysqlTxt)
		return res, nil
	}
	if reward.UserID != in.UserId || reward.CompanyID != in.CompanyId || reward.AwardStatus != int8(promotion.SignInAwardStatus_SignInAwardStatusWaitCollect) {
		res = packageBaseResponse(svcErr.SvcErrorPermission, svcErr.ErrorPermissionTxt)
		return res, nil
	}
	if reward.ExpireTime <= time.Now().UnixMilli() && reward.ExpireTime != 0 {
		res = packageBaseResponse(svcErr.SvcErrorNoRecord, svcErr.ErrorNoRecordTxt)
		return res, nil
	}

	// 通过kafka通知发放奖励金
	msg := mq.SignInDisbursementSync{
		Reward: reward,
	}
	data, _ := json.Marshal(msg)
	err = l.svcCtx.Kafka.Publish(mq.TopicSignInDisbursement, &broker.Message{
		Body: data,
		Header: map[string]string{
			kafkaPlugin.ShardKey: strconv.FormatInt(reward.UserID, 10),
		},
	})
	if err != nil {
		l.Errorf("publish mq publish err(%+v)", err)
		res.Code = svcErr.SvcErrorKafka
		res.Message = svcErr.ErrorKafkaTxt
		return res, nil
	}

	return res, nil
}
