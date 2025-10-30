ALTER TABLE `promotion` ADD COLUMN `user_type` BIGINT NOT NULL DEFAULT 0 COMMENT '活动用户类型';

UPDATE promotion p
    JOIN promotion_refer r ON p.id = r.promotion_id
    JOIN invite_promotion_custom c ON r.id = c.promotion_refer_id
SET p.user_type = CASE
    WHEN JSON_CONTAINS(c.applicable_user_types, '1', '$')
      AND JSON_CONTAINS(c.applicable_user_types, '2', '$') THEN 6
    WHEN JSON_CONTAINS(c.applicable_user_types, '1', '$') THEN 2
    WHEN JSON_CONTAINS(c.applicable_user_types, '2', '$') THEN 4
    ELSE p.user_type
END;

