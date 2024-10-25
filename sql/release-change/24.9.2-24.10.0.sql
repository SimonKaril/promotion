ALTER TABLE user_invitation_stat
    ADD COLUMN agent_id bigint default 0 COMMENT '代理ID',
    ADD index idx_inviter_id(inviter_id);

SET sql_safe_updates = 0;

UPDATE user_invitation_stat i
    JOIN users u ON i.inviter_id = u.id
    SET i.agent_id = u.agent_id;

SET sql_safe_updates = 1;