package promotionStatus

import "errors"

var (
	MySqlError = errors.New("mysql error")
	RpcError   = errors.New("rpc error")
)
