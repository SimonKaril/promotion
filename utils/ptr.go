package utils

// Int8Ptr 返回一个指向给定 int8 的指针，用于带 DB default 的可空字段（例如 PromotionTransaction.Status）
// gorm 看到 nil 会跳过该列让 DB default 生效，看到非 nil 才会显式写入
func Int8Ptr(v int8) *int8 {
	return &v
}
