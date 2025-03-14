ALTER TABLE promotion
    ADD COLUMN `auto_spin` bool default false COMMENT '转盘专用的自动抽奖';
ALTER TABLE lucky_wheel_prize
    ADD COLUMN `currency` varchar(16) default '' COMMENT '转盘currency下的奖项';
