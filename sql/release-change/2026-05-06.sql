CREATE TABLE `promotion_ebulk_rewards_config` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键id',
  `promotion_id` bigint NOT NULL DEFAULT 0 COMMENT '红利活动id',
  `company_id` bigint NOT NULL DEFAULT '0' COMMENT '公司id',
  `create_by` varchar(127) NOT NULL DEFAULT '' COMMENT '创建人',
  `update_by` varchar(127) NOT NULL DEFAULT '' COMMENT '更新人',
  `create_by_id` bigint NOT NULL DEFAULT '0' COMMENT '创建人id',
  `update_by_id` bigint NOT NULL DEFAULT '0' COMMENT '更新人id',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态 1 草稿 2正常状态 3终止状态',
  `distribution_group` tinyint NOT NULL DEFAULT '0' COMMENT '发放人群: 0全部, 1指定, 2按会员银行类型',
  `distribution_mode` tinyint NOT NULL DEFAULT '0' COMMENT '发放模式: 0固定模式, 1随机模式',
  `collection_mode` tinyint NOT NULL DEFAULT '0' COMMENT '领取模式: 0上线发送, 1定时任务发送',
  `site_message` varchar(500) NOT NULL DEFAULT '' COMMENT '站内信内容',
  `site_message_switch` tinyint NOT NULL DEFAULT '0' COMMENT '站内信开关0关闭，1开启默认关闭',
  `cron_time` varchar(20) NOT NULL DEFAULT '' COMMENT '执行时间15:30',
  `currency` varchar(10) NOT NULL DEFAULT '' COMMENT '币种',
  `award` json DEFAULT NULL COMMENT '奖励配置详情(VIP列表、金额范围、流水倍数等)',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_promotion` (`promotion_id`),
  KEY `idx_company_id` (`company_id`)
)  COMMENT='批量奖励任务配置表';


CREATE TABLE `promotion_ebulk_rewards_config_numbers` (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键id',
    `promotion_id` bigint NOT NULL DEFAULT 0 COMMENT '红利活动id',
    `user_id` bigint NOT NULL DEFAULT 0 COMMENT '会员id',
    `agent_id` bigint NOT NULL DEFAULT 0 COMMENT '会员上级id',
    `company_id` bigint NOT NULL DEFAULT 0 COMMENT '公司id',
    `subscript` int NOT NULL DEFAULT 0 COMMENT 'subscript,对应奖励下标，数组的index',
    `created_at` bigint NOT NULL DEFAULT '0' COMMENT '创建时间(秒级时间戳)',
    PRIMARY KEY (`id`),
    -- 复合索引：大幅提升查询特定活动下会员名单的速度
    UNIQUE KEY `uniq_promotion` (`user_id`, `promotion_id`),
    -- 如果需要反查某个用户参加了哪些活动，可以开启下方索引
    KEY `idx_promotion_id_subscript` (`promotion_id`,`subscript`),
    KEY `idx_company_id` (`company_id`)
)  COMMENT='指定会员配置关联表'