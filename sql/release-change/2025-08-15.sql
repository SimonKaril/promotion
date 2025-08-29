-- 增加银行类型列表
ALTER TABLE `promotion` ADD COLUMN `bank_type_list` json default NULL comment '银行类型列表' AFTER `type_list`;
