ALTER TABLE user_invitation_stat
    ADD COLUMN agent_id bigint default 0 COMMENT '代理ID',
    ADD index idx_inviter_id(inviter_id);

ALTER TABLE promotion_transaction
    ADD COLUMN `key` tinyint default 0 COMMENT '活动类型';

ALTER TABLE promotion_transaction
    ADD COLUMN `source` tinyint default 0 COMMENT '奖金来源，1: 邀请活动 作为推荐人 邀请的 被推荐人 达标给予的奖励 2: 邀请活动 作为被推荐人 充值/下注达到标准得到的活动金';

ALTER TABLE promotion_transaction
    ADD COLUMN `company_id` bigint default 0 COMMENT '公司Id';

SET sql_safe_updates = 0;

UPDATE user_invitation_stat i
    JOIN users u ON i.inviter_id = u.id
    SET i.agent_id = u.agent_id;

UPDATE promotion_transaction pt
JOIN promotion p
ON pt.promotion_id = p.id
SET pt.key = p.key;

UPDATE promotion_transaction pt
    JOIN user_invitation_stat uis
    ON pt.user_id = uis.inviter_id
SET pt.company_id = uis.company_id;

SET sql_safe_updates = 1;

ALTER TABLE promotion_transaction
    ADD index idx_user_id_company_id_source(user_id, company_id, source);
