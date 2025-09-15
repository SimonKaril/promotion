ALTER TABLE promotion_transaction ADD INDEX idx_user_prom (user_id, promotion_id);
DROP INDEX idx_user_id ON promotion_transaction;

DROP INDEX idx_user_promotion ON user_spin_times_record_detail;
ALTER TABLE user_spin_times_record_detail ADD INDEX idx_user_prom (user_id, promotion_id);

ALTER TABLE user_spin_times_record
    ADD COLUMN create_date DATE NOT NULL DEFAULT '1970-01-01' COMMENT '日期',
    ADD INDEX idx_user_date (user_id, create_date DESC);
UPDATE user_spin_times_record SET create_date = FROM_UNIXTIME(create_time / 1000, '%Y-%m-%d');
