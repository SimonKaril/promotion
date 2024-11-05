ALTER TABLE user_invitation_stat
    ADD COLUMN agent_id bigint default 0 COMMENT '代理ID',
    ADD index idx_inviter_id(inviter_id);

ALTER TABLE promotion_transaction
    ADD COLUMN `key` tinyint default 0 COMMENT '活动类型';

SET sql_safe_updates = 0;

UPDATE user_invitation_stat i
    JOIN users u ON i.inviter_id = u.id
    SET i.agent_id = u.agent_id;

UPDATE promotion_transaction pt
JOIN promotion p
ON pt.promotion_id = p.id
SET pt.key = p.key;

SET sql_safe_updates = 1;
