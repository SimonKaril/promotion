package db

import (
	"context"
	"time"

	"git.168tzi.com/cash/common/database/mixin"
	"git.168tzi.com/cash/promotion/dao/model"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type DaoManager struct {
	conn gorm.DB
}

func (d *DaoManager) DepositPromotionDao() DepositPromotionDao {
	return newDepositPromotionOpr(d.conn)
}

func (d *DaoManager) FirstDepositPromotionDao() FirstDepositPromotionDao {
	return newFirstDepositPromotionOpr(d.conn)
}

func (d *DaoManager) RegisterPromotionDao() RegisterPromotionDao {
	return newRegisterPromotionOpr(d.conn)
}

func (d *DaoManager) PromotionDao() PromotionDao {
	return newPromotionOpr(d.conn)
}

func (d *DaoManager) PromotionTransactionDao() PromotionTransactionDao {
	return newPromotionTransactionOpr(d.conn)
}

func (d *DaoManager) PromotionReferDao() PromotionReferDao {
	return newPromotionReferDao(d.conn)
}

func (d *DaoManager) UserInvitePromotionDao() UserInvitationPromotionDao {
	return newInvitePromotionOpr(d.conn)
}

func (d *DaoManager) UserInvitationStatsDao() UserInvitationStatsDao {
	return newUserInvitationStatsOpr(d.conn)
}

func (d *DaoManager) LuckyWheelPromotionDao() LuckyWheelPromotionDao {
	return newLuckyWheelPromotionOpr(d.conn)
}

func (d *DaoManager) LuckWheelPrizeDao() LuckyWheelPrizeDao {
	return newLuckyWheelPrizeOpr(d.conn)
}

func (d *DaoManager) UserSpinsDao() UserSpinsDao {
	return newUserSpinsOpr(d.conn)
}

func (d *DaoManager) UserJoinRecordDao() UserJoinRecordDao {
	return newUserJoinRecordOperator(d.conn)
}

func (d *DaoManager) TransactionDao() TransactionDao {
	return newTransactionOperator(d.conn)
}

func (d *DaoManager) ExternalPromotionDao() ExternalPromotionDao {
	return newExternalPromotionOpr(d.conn)
}

func (d *DaoManager) UserSpinTimesRecordDao() UserSpinTimesRecordDao {
	return newUserSpinTimesRecordOpr(d.conn)
}

func (d *DaoManager) UserSpinTimesRecordDetailDao() UserSpinTimesRecordDetailDao {
	return newUserSpinTimesRecordDetailOpr(d.conn)
}

func (d *DaoManager) UserAmountFlowDao() UserAmountFlowDao {
	return newUserAmountFlowOpr(d.conn)
}

func (d *DaoManager) UserAutoSpinRecordDao() UserAutoSpinRecordDao {
	return newUserAutoSpinOpr(d.conn)
}

func (d *DaoManager) UserMetaDataDao() UserMetaDataDao {
	return newUserMetaDataOpr(d.conn)
}

func (d *DaoManager) SignInPromotionDao() SignInPromotionDao {
	return newSignInPromotionOpr(d.conn)
}

func (d *DaoManager) SignInRewardDao() UserSignInRewardDao {
	return newSignInRewardOpr(d.conn)
}

func (d *DaoManager) SignInRecordDao() UserSignInRecordDao {
	return newSignInRecordOpr(d.conn)
}

func (d *DaoManager) EBulkRewardsConfigDao() EBulkRewardsConfigDao {
	return newEBulkRewardsConfigOpr(d.conn)
}

func (d *DaoManager) EBulkRewardsConfigNumbersDao() EBulkRewardsConfigNumbersDao {
	return newEBulkRewardsConfigNumbersOpr(d.conn)
}

func NewDaoManager(conn gorm.DB) DaoManager {
	return DaoManager{
		conn: conn,
	}
}

type Scopef = func(db *gorm.DB) *gorm.DB

type DepositPromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.DepositPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.DepositPromotion, error)
	Create(ctx context.Context, promotion *model.DepositPromotion) error
	Update(ctx context.Context, promotion *model.DepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error
	List(ctx context.Context, scope ...Scopef) ([]model.DepositPromotion, int64, error)
}

type FirstDepositPromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.FirstDepositPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.FirstDepositPromotion, error)
	Create(ctx context.Context, promotion *model.FirstDepositPromotion) error
	Update(ctx context.Context, promotion *model.FirstDepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error
	List(ctx context.Context, scope ...Scopef) ([]model.FirstDepositPromotion, int64, error)
}

type RegisterPromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.RegisterPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.RegisterPromotion, error)
	Create(ctx context.Context, promotion *model.RegisterPromotion) error
	List(ctx context.Context, scope ...Scopef) ([]model.RegisterPromotion, int64, error)
	BulkUpdates(ctx context.Context, args *BulkUpdateRegisterArgs) error
}

type UserInvitationPromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.InvitePromotion, error)
	Create(ctx context.Context, promotion *model.InvitePromotion) (*model.InvitePromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.InvitePromotion, error)
	List(ctx context.Context, scope ...Scopef) ([]model.InvitePromotion, int64, error)
	BulkUpdates(ctx context.Context, args *BulkUpdateInviteArgs) error
}

type PromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.Promotion, error)
	GetWithBankType(ctx context.Context, id int64, userBank []string, scopes ...Scopef) (*model.Promotion, error)
	List(ctx context.Context, scope ...Scopef) ([]model.Promotion, int64, error)
	ListWithBankType(ctx context.Context, userBank []string, scope ...Scopef) ([]model.Promotion, int64, error)
	Count(ctx context.Context, scope ...Scopef) (int64, error)
	Save(ctx context.Context, prom *model.Promotion) error
	GroupByCompanyId(ctx context.Context, scope ...Scopef) ([]model.Promotion, error)
	GetByModel(ctx context.Context, where *model.Promotion, scope ...Scopef) (*model.Promotion, error)
}

type PromotionTransactionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, transactionId string) (*model.PromotionTransaction, error)
	GetByIdUnscoped(ctx context.Context, id int64) (*model.PromotionTransaction, error)
	GetByUniqueKey(ctx context.Context, uniqueKey string) (*model.PromotionTransaction, error)
	ListByUniqueKeys(ctx context.Context, uniqueKeys []string) ([]*model.PromotionTransaction, error)
	ListUndeletedByTransactionIds(ctx context.Context, transactionIds []string) ([]*model.PromotionTransaction, error)
	GetByModel(ctx context.Context, where model.PromotionTransaction) (*model.PromotionTransaction, error)
	Create(ctx context.Context, transaction ...*model.PromotionTransaction) error
	CreateInviteTransaction(ctx context.Context, transaction *model.PromotionTransaction) error
	BatchCreateInviteTransaction(ctx context.Context, transactions []*model.PromotionTransaction) error
	UpdateStatusByIds(ctx context.Context, ids []int64, status int8) error
	SoftDeleteAndMarkFailed(ctx context.Context, ids []int64) error
	List(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) ([]model.PromotionTransaction, error)
	ListWithScope(ctx context.Context, scopes ...Scopef) ([]model.PromotionTransaction, error)
	CountWithScope(ctx context.Context, scopes ...Scopef) (int64, error)
	ListByGroup(ctx context.Context, scopes ...Scopef) ([]model.PromotionTransactionExt, error)
	Sum(ctx context.Context, where model.PromotionTransaction, createStart, createEnd int64) (decimal.Decimal, error)
	FindInviterTransactions(ctx context.Context, scope ...Scopef) ([]model.PromotionTransactionExt, error)
	Counts(ctx context.Context, scope ...Scopef) ([]model.PromotionTransactionCountExt, error)
	GroupUserAutoSpinBonus(ctx context.Context, userId, promotionId int64) ([]*model.PromotionTransaction, error)
}

type PromotionReferDao interface {
	mixin.SessionMixinInterface
	DeleteByPromotionId(ctx context.Context, promotionId int64) error
	UpdateDeposit(ctx context.Context, promotion *model.DepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error
	UpdateFirstDeposit(ctx context.Context, promotion *model.FirstDepositPromotion, disableGameTypeIds []int64, disableConditionId []int64, disableCurrencyId []int64) error
}

type UserInvitationStatsDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, stat *model.UserInvitationStat) (*model.UserInvitationStat, error)
	Create(ctx context.Context, stats *model.UserInvitationStat) (*model.UserInvitationStat, error)
	List(ctx context.Context, scope ...Scopef) ([]model.UserInvitationStat, int64, error)
	PageList(ctx context.Context, scope ...Scopef) ([]model.UserInvitationStat, error)
	Count(ctx context.Context, scope ...Scopef) (int64, error)
	InviterIdListGroupInviterOrderTime(ctx context.Context, scope ...Scopef) ([]int64, error)
	CountGroupByInviter(ctx context.Context, scope ...Scopef) (InviterInviteCounts, error)
	Update(ctx context.Context, update *model.UserInvitationStat) error
	BatchUpdateInviteeDisbursed(ctx context.Context, ids []int64) error
	BatchUpdateDisbursed(ctx context.Context, ids []int64) error
	RevertDisbursed(ctx context.Context, inviteeId, inviterId int64, isInvitee bool) error
	DistinctIntRow(ctx context.Context, name string, scope ...Scopef) ([]int64, error)
}

type LuckyWheelPromotionDao interface {
	mixin.SessionMixinInterface
	Create(ctx context.Context, promotion *model.LuckyWheelPromotion) (*model.LuckyWheelPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64, scope ...Scopef) (*model.LuckyWheelPromotion, error)
	ListByPromotionIds(ctx context.Context, promotionIds []int64, scope ...Scopef) ([]model.LuckyWheelPromotion, error)
	Get(ctx context.Context, id int64) (*model.LuckyWheelPromotion, error)
	BulkUpdates(ctx context.Context, args *BulkUpdateLuckyWheelArgs) error
}

type LuckyWheelPrizeDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.LuckyWheelPrize, error)
	GetByModel(ctx context.Context, where *model.LuckyWheelPrize) ([]*model.LuckyWheelPrize, error)
	AwardPrize(ctx context.Context, userId, promotionId, prizeId, conditionId, companyId int64, transactionId, newUniqueKey, currency, timezone string) (bool, error)
	AwardPrizeForAutoLottery(ctx context.Context, prizeId, conditionId, companyId int64, transactionId, newUniqueKey string, record *model.UserSpinTimesRecord, originPrize *model.LuckyWheelPrize) (bool, error)
	GetTodayUserSpinTimesRecord(ctx context.Context, db *gorm.DB, userId, promotionId int64, currency, timezone string) (*model.UserSpinTimesRecord, error)
	ResetPrizeAwardedTimes(ctx context.Context, prizeId int64, now time.Time) error
}

type UserSpinsDao interface {
	mixin.SessionMixinInterface
	Count(ctx context.Context, scopes ...Scopef) (int64, error)
	List(ctx context.Context, scopes ...Scopef) ([]model.UserSpins, error)
}

type UserJoinRecordDao interface {
	mixin.SessionMixinInterface
	List(ctx context.Context, userId int64, scopes ...Scopef) ([]model.UserJoinRecord, error)
	Records(ctx context.Context, userId int64, scopes ...Scopef) ([]model.UserJoinRecord, error)
	Create(ctx context.Context, userId int64, promotionId int64) error
	Delete(ctx context.Context, userId, promotionId int64) (bool, error)
	Count(ctx context.Context, userId int64, scopes ...Scopef) (int64, error)
	Get(ctx context.Context, userId int64, scopes ...Scopef) (*model.UserJoinRecord, error)
	Save(ctx context.Context, record ...*model.UserJoinRecord) error
	RevertCompleteTime(ctx context.Context, ids []int64) error
	ListByUserIds(ctx context.Context, userIds []int64, scopes ...Scopef) ([]model.UserJoinRecord, error)
}

type TransactionDao interface {
	TransactionWithSessionForwardV2(ctx context.Context, fs []func(ctx context.Context) error) error
	Execute(ctx context.Context, sql string) error
}

type ExternalPromotionDao interface {
	mixin.SessionMixinInterface
	Save(ctx context.Context, promotion *model.ExternalPromotion) (*model.ExternalPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.ExternalPromotion, error)
	Get(ctx context.Context, id int64) (*model.ExternalPromotion, error)
}

type UserSpinTimesRecordDao interface {
	GetByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (*model.UserSpinTimesRecord, error)
	Save(ctx context.Context, m ...*model.UserSpinTimesRecord) error
	Create(ctx context.Context, m ...*model.UserSpinTimesRecord) error
	GetNearestRecordByUserIds(ctx context.Context, userIds []int64, promotionId int64) ([]*model.UserSpinTimesRecord, error)
	PageListUserIds(ctx context.Context, promotionId int64, pageSize, offset int) ([]*model.UserSpinTimesRecord, error)
	PageListByDate(ctx context.Context, scopes ...Scopef) (int64, []*model.UserSpinTimesRecord, error)
	CountByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error)
	ListByUserIds(ctx context.Context, userIds []int64, promotionId int64, scopes ...Scopef) ([]*model.UserSpinTimesRecord, error)
	ClearUserLotteryTimes(ctx context.Context, promotionId int64) error
	SumUsedTimesByModel(ctx context.Context, where *model.UserSpinTimesRecord, scopes ...Scopef) (int64, error)
}

type UserSpinTimesRecordDetailDao interface {
	GetByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail) (*model.UserSpinTimesRecordDetail, error)
	Exist(ctx context.Context, where *model.UserSpinTimesRecordDetail) (bool, error)
	Count(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, error)
	Save(ctx context.Context, m ...*model.UserSpinTimesRecordDetail) error
	Create(ctx context.Context, m ...*model.UserSpinTimesRecordDetail) error
	PageListByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, []model.UserSpinTimesRecordDetail, error)
	CountByModel(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (int64, error)
	GetLast(ctx context.Context, where *model.UserSpinTimesRecordDetail, scopes ...Scopef) (*model.UserSpinTimesRecordDetail, error)
}

type UserAmountFlowDao interface {
	ListByUserIdsAndPromotion(ctx context.Context, userIds []int64, promotionId int64) ([]model.UserAmountFlow, error)
	ListByUserId(ctx context.Context, userId, promotionId int64) ([]model.UserAmountFlow, error)
	GetByModel(ctx context.Context, where *model.UserAmountFlow, scopes ...Scopef) (*model.UserAmountFlow, error)
	Save(ctx context.Context, m *model.UserAmountFlow) error
	UpdateByModel(ctx context.Context, where *model.UserAmountFlow, addAmountFlow int64) error
	Create(ctx context.Context, data []*model.UserAmountFlow) error
	ListByUserIds(ctx context.Context, userIds []int64, scopes ...Scopef) ([]model.UserAmountFlow, error)
	ListByPromotionIds(ctx context.Context, promotionIds []int64, scopes ...Scopef) ([]model.UserAmountFlow, error)
}

type UserAutoSpinRecordDao interface {
	GroupUserBonus(ctx context.Context, promotionId, userId int64) ([]*model.UserAutoSpinRecord, error)
	Create(ctx context.Context, data *model.UserAutoSpinRecord) error
}

type UserMetaDataDao interface {
	GetLatestByKey(ctx context.Context, key string) (*model.UserMetaData, error)
	ListByKeys(ctx context.Context, keys []string) ([]*model.UserMetaData, error)
	Save(ctx context.Context, data *model.UserMetaData) error
}

type SignInPromotionDao interface {
	mixin.SessionMixinInterface
	Get(ctx context.Context, id int64) (*model.SignInPromotion, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.SignInPromotion, error)
	Create(ctx context.Context, promotion *model.SignInPromotion) error
	Update(ctx context.Context, promotion *model.SignInPromotion, disableConditionId []int64, disableCurrencyId []int64) error
	List(ctx context.Context, scope ...Scopef) ([]model.SignInPromotion, int64, error)
}

type UserSignInRewardDao interface {
	Get(ctx context.Context, id int64) (*model.UserSignInReward, error)
	GetByModel(ctx context.Context, record *model.UserSignInReward, scopes ...Scopef) (*model.UserSignInReward, error)
	List(ctx context.Context, scope ...Scopef) ([]*model.UserSignInReward, error)
	Page(ctx context.Context, size, page int, bankType string, scope ...Scopef) ([]*model.UserSignInReward, int64, error)
	Save(ctx context.Context, record *model.UserSignInReward) error
	BatchCreate(ctx context.Context, records []*model.UserSignInReward) error
	UpdateColumn(ctx context.Context, column string, value any, scope ...Scopef) error
}

type UserSignInRecordDao interface {
	GetByModel(ctx context.Context, record *model.UserSignInRecord, scopes ...Scopef) (*model.UserSignInRecord, error)
	Save(ctx context.Context, record *model.UserSignInRecord) error
	GetNotGenerateData(ctx context.Context, scopes ...Scopef) ([]*model.UserSignInRecord, error)
	BatchSave(ctx context.Context, records []*model.UserSignInRecord) error
	Del(ctx context.Context, record *model.UserSignInRecord) error
}

// EBulkRewardsConfigDao 对应表 promotion_ebulk_rewards_config
type EBulkRewardsConfigDao interface {
	mixin.SessionMixinInterface
	Create(ctx context.Context, row *model.EBulkRewardsConfig) error
	Update(ctx context.Context, row *model.EBulkRewardsConfig) error
	Get(ctx context.Context, id uint64) (*model.EBulkRewardsConfig, error)
	GetByPromotionId(ctx context.Context, promotionId int64) (*model.EBulkRewardsConfig, error)
	GetWithDetails(ctx context.Context, id uint64, promotionId int64) (*model.EBulkRewardsConfig, error)
	List(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, int64, error)
	ListWithPromotionAndNumbers(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, int64, error)
	ListWithPromotion(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfig, error)
}

// EBulkRewardsConfigNumbersDao 对应表 promotion_ebulk_rewards_config_numbers
type EBulkRewardsConfigNumbersDao interface {
	mixin.SessionMixinInterface
	Create(ctx context.Context, row *model.EBulkRewardsConfigNumbers) error
	BatchCreate(ctx context.Context, rows []*model.EBulkRewardsConfigNumbers) error
	Update(ctx context.Context, row *model.EBulkRewardsConfigNumbers) error
	Get(ctx context.Context, id uint64) (*model.EBulkRewardsConfigNumbers, error)
	GetByPromotionAndUser(ctx context.Context, promotionId, userId int64) (*model.EBulkRewardsConfigNumbers, error)
	ListByPromotionId(ctx context.Context, promotionId []int64, scopes ...Scopef) ([]model.EBulkRewardsConfigNumbers, error)
	List(ctx context.Context, scope ...Scopef) ([]model.EBulkRewardsConfigNumbers, int64, error)
	DeleteByPromotionId(ctx context.Context, promotionId int64) error
}
