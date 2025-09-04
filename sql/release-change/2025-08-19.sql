ALTER TABLE lucky_wheel_prize
    ADD COLUMN awarded_reset_period INT NOT NULL DEFAULT 0 COMMENT '奖品发放次数重置周期，0表示不重置，1表示每日重置，7表示每周重置，30表示每月重置',
    ADD COLUMN last_reset_time TIMESTAMP NULL COMMENT '上一次重置时间';

ALTER TABLE promotion_game_type
    ADD COLUMN game_type_key varchar(32) NOT NULL DEFAULT '' COMMENT '游戏key',
	ADD COLUMN category_key varchar(32) NULL DEFAULT '' COMMENT '游戏种类key';

SET SQL_SAFE_UPDATES = 0;

UPDATE promotion_game_type p
    JOIN game_categories g ON p.type = g.id
    SET p.category_key = g.key;

UPDATE promotion_game_type p
    JOIN games g ON p.sub_type = g.id
    JOIN game_types gt ON gt.id = g.game_type_id
    SET p.game_type_key = g.game_type_key;

SET SQL_SAFE_UPDATES = 1;