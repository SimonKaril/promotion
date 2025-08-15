alter table promotion_game_type
    add column `category_key` varchar(32) NULL DEFAULT '' COMMENT '游戏大类key';
alter table promotion_game_type
    add column `game_type_key` varchar(32) default '' not null comment '游戏子类key';