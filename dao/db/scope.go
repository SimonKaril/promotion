package db

import (
	"fmt"

	"git.168tzi.com/cash/promotion/types/promotion"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func CurrencyCodeScope(currencyCode string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("JSON_CONTAINS(currency_code, ?)", fmt.Sprintf(`"%s"`, currencyCode))
	}
}

func PromotionFilterScope(scopef ...Scopef) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.InnerJoins("Promotion", db.Scopes(scopef...))
	}
}

func EventTimeScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_start <= ? and event_end >= ?", timeStamp, timeStamp)
	}
}

func EventStartTimeBeforeScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_start <= ?", timeStamp)
	}
}

func EventEndNearTwoDays(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("(event_end >= ? and event_end <= ?) or (delete_time >= ? and delete_time <= ?)", timeStamp-3600000*48, timeStamp, timeStamp-3600000*48, timeStamp)
	}
}

func EventEndTimeAfterScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_end >= ?", timeStamp)
	}
}

func EventEndTimeBeforeScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_end < ?", timeStamp)
	}
}

func DisabledScope(disabled bool) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("disabled = ?", disabled)
	}
}

func MemberCreateTimeScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("member_create_start <= ? and member_create_end >= ?", timeStamp, timeStamp)
	}
}

func CreateTimeBetweenScope(start, end int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("create_time BETWEEN ? AND ?", start, end)
	}
}

func UserIdScope(userId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		if userId <= 0 {
			return db
		}
		return db.Where("user_id = ?", userId)
	}
}

func UserIdsInScope(userIds []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("user_id IN ?", userIds)
	}
}

func PromotionIdScope(promotionId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		if promotionId <= 0 {
			return db
		}
		return db.Where("promotion_id = ?", promotionId)
	}
}

func PromotionTypeScope(pType int32) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		if pType == 0 {
			return db
		}
		return db.Where(datatypes.JSONArrayQuery("type_list").Contains(pType))
	}
}

func PaginationScope(offset, limit int) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset(offset).Limit(limit)
	}
}

func Limit(limit int) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Limit(limit)
	}
}

func PromotionEventOverlapScope(start, end int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_start <= ? and event_end >= ?", end, start)
	}
}

func PromotionKeyScope(key int32) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`key` = ?", key)
	}
}

func PromotionKeyInScope(key []int32) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`key` IN (?)", key)
	}
}

func PromotionCompanyScope(companyId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`company_id` = ?", companyId)
	}
}

func PromotionKeyNotInScope(keys []int32) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`key` not in(?)", keys)
	}
}

func PromotionIdsScope(ids []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`id` IN (?)", ids)
	}
}

func PromotionSourceScope(source int) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`source` = ?", source)
	}
}

// invite promotion stat scopes
func InviteStatRegisterTimeRangeScope(start, end int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_register_time BETWEEN ? AND ?", start, end)
	}
}

func InviteStatCompanyScope(companyId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("`company_id` = ?", companyId)
	}
}

func InviteStatDisbursedScope(disbursed bool) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("disbursed = ?", disbursed)
	}
}

func InviteStatInviteeDisbursedScope(disbursed bool) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_disbursed = ?", disbursed)
	}
}

func InviteStatInviter(inviterId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("inviter_id = ?", inviterId)
	}
}

func InviteStatInvitee(inviteeId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_id = ?", inviteeId)
	}
}

func InviteStatInviteeIdsScope(inviteeIds []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_id IN (?)", inviteeIds)
	}
}

func PromotionTitleScope(title string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("title = ?", title)
	}
}

func IdsScope(ids []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("id IN (?)", ids)
	}
}

func UnScoped() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Unscoped()
	}
}

func NotIdScope(id int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Not("id = ?", id)
	}
}

func InviteStatAgentIdScope(agentId int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("agent_id = ?", agentId)
	}
}

func InviteStatRegisterTimeAboveScope(start int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_register_time >= ?", start)
	}
}

func InviteStatRegisterTimeBelowScope(end int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_register_time <= ?", end)
	}
}

func InviteStatInInviterIds(inviteeIds []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("inviter_id IN ?", inviteeIds)
	}
}

func InviteStatInInviteeIds(inviteeIds []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("invitee_id IN ?", inviteeIds)
	}
}

func DistinctRow(name string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Distinct(name)
	}
}

func PromotionIdsInScope(promotionIds []int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		if len(promotionIds) <= 0 {
			return db
		}
		return db.Where("promotion_id IN ?", promotionIds)
	}
}

func DescOrder(order string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Order(order + " DESC")
	}
}

func AscOrder(order string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Order(order + " ASC")
	}
}

func Selects(names ...string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Select(names)
	}
}

func Groups(name string) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Group(name)
	}
}

func QuitTimeScope(quietTime int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("quit_time = ?", quietTime)
	}
}

func CompleteTimeScope(completeTime int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("complete_time = ?", completeTime)
	}
}

func Quit(timestamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("quit_time = ?", timestamp)
	}
}

func Completed(timestamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("complete_time = ?", timestamp)
	}
}

func Where(key string, value interface{}) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(key, value)
	}
}

func JoinWhere(tableName, key string, value interface{}) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(tableName+"."+key, value)
	}
}

func Join(sql string, args ...interface{}) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Joins(sql, args...)
	}
}

func ShowSwitchScope(showSwitchType promotion.ShowSwitchType) Scopef {
	off := 0
	on := 1
	showSwitch := off
	if showSwitchType == promotion.ShowSwitchType_ShowSwitchTypeOn {
		showSwitch = on
	}

	return func(db *gorm.DB) *gorm.DB {
		return db.Where("show_switch = ?", showSwitch)
	}
}

// EBulkRewardsJoinPromotionScope 列表/统计时关联 promotion 并按活动类型过滤为批量奖励
func EBulkRewardsJoinPromotionScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Joins("inner JOIN promotion ON promotion.id = promotion_ebulk_rewards_config.promotion_id").
			Where("promotion.key = ?", int32(promotion.PromotionType_PromotionTypeBulkRewards))
	}
}

// EBulkRewardsListOrderScope 列表排序（依赖已 JOIN promotion）
func EBulkRewardsListOrderScope() Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Order("promotion.sort DESC, promotion.id DESC")
	}
}

// EBulkRewardsScheduledDispatchScope 定时任务发放：任务状态「正常」、领取模式为定时任务、活动在 now 时刻进行中且未停用（需已 JOIN promotion）
func EBulkRewardsScheduledDispatchScope(collectionMode int32) Scopef {
	return func(d *gorm.DB) *gorm.DB {
		return d.Where("promotion_ebulk_rewards_config.status in (?)", []int32{int32(promotion.BulkRewardsStatus_Cancel), int32(promotion.BulkRewardsStatus_Collect)}).
			Where("promotion_ebulk_rewards_config.collection_mode = ?", collectionMode)
	}
}

// EBulkRewardsCronTimeMatchScope 定时执行时间匹配（cron_time 格式 HH:MM，需已 JOIN promotion_ebulk_rewards_config）
func EBulkRewardsCronTimeMatchScope(cronHHMM string) Scopef {
	return func(d *gorm.DB) *gorm.DB {
		return d.Where("promotion_ebulk_rewards_config.cron_time = ?", cronHHMM)
	}
}

// EBulkRewardsCompanyScope 按公司过滤批量奖励任务
func EBulkRewardsCompanyScope(companyId int64) Scopef {
	return func(d *gorm.DB) *gorm.DB {
		return d.Where("promotion_ebulk_rewards_config.company_id = ?", companyId)
	}
}

// EBulkRewardsNumbersUserScope 指定会员名单按 user_id 过滤
func EBulkRewardsNumbersUserScope(userId int64) Scopef {
	return func(d *gorm.DB) *gorm.DB {
		return d.Where("user_id = ?", userId)
	}
}

// PromotionEventOverlapWindowScope 活动时间与 [windowStart, windowEnd] 有交集（需在已 JOIN promotion 的查询上使用）
func PromotionEventOverlapWindowScope(windowStart, windowEnd int64) Scopef {
	return func(d *gorm.DB) *gorm.DB {
		return d.Where("promotion.event_start <= ? AND promotion.event_end >= ?", windowEnd, windowStart)
	}
}

func EventStartTimeAfterScope(timeStamp int64) Scopef {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("event_start > ?", timeStamp)
	}
}
