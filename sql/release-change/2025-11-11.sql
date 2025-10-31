ALTER TABLE `promotion` ADD COLUMN `member_type` BIGINT NOT NULL DEFAULT 0 COMMENT '活动会员类型';
UPDATE promotion SET `member_type` = 6 WHERE id > 0;

