ALTER TABLE user_invitation_stat ADD COLUMN agent_id bigint default 0 COMMENT '代理ID';
ALTER TABLE user_invitation_stat ADD index idx_inviter_id(inviter_id);
