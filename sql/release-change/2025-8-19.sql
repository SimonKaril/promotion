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
    SET p.game_type_key = g.game_key;

SET SQL_SAFE_UPDATES = 1;