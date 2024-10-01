package promEnum

const (
	SumLuckyWheelPrizeProbability = 10000
)

const Unknown = "Unknown"

type CurrencyType int

const (
	CurrencyTypeUnknown CurrencyType = iota
	CurrencyTypeCNY
	CurrencyTypeUSDT
	CurrencyTypeVND
)

func (currency CurrencyType) String() string {
	switch currency {
	case CurrencyTypeUnknown:
		return Unknown
	case CurrencyTypeCNY:
		return "CNY"
	case CurrencyTypeUSDT:
		return "USDT"
	case CurrencyTypeVND:
		return "VND"
	default:
		return Unknown
	}
}
