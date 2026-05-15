-- promotion_transaction 增加 status / update_time / delete_time 字段，并把唯一索引扩展 delete_time
-- 配合 workflows/depositPromotion.go、workflows/signInPromotionDisbursementWorkflow.go 的状态机：
--   status=0 仅 insert（pending），status=1 grpc 成功，status=2 失败（同时 delete_time != 0 走软删）
-- 把 delete_time 拼进唯一索引后，失败行（delete_time != 0）不会阻塞下一次 retry 重新 insert。

ALTER TABLE promotion_transaction
    ADD COLUMN `status`      tinyint NOT NULL DEFAULT 1 COMMENT '0=pending(only insert), 1=granted(grpc ok), 2=failed/deleted',
    ADD COLUMN `update_time` bigint  NOT NULL DEFAULT 0 COMMENT '更新时间(ms)',
    ADD COLUMN `delete_time` bigint  NOT NULL DEFAULT 0 COMMENT '软删时间(ms), 0 表示未删除';

UPDATE promotion_transaction SET `status` = 1;

ALTER TABLE promotion_transaction
    DROP INDEX idx_transaction_id_promotion_id_condition_id,
    ADD UNIQUE INDEX idx_transaction_id_promotion_id_condition_id_delete_time
        (transaction_id, promotion_id, condition_id, delete_time);
