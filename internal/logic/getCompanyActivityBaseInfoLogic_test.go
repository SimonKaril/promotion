package logic

import (
	"os"
	"testing"

	"git.168tzi.com/cash/promotion/internal/base"
	"git.168tzi.com/cash/promotion/types/promotion"
	"gopkg.in/yaml.v3"
)

func TestGetPromotionTypeTitleByLanguage(t *testing.T) {
	// Initialize LanguageInfo for testing
	initLanguageInfo(t)

	tests := []struct {
		name     string
		key      promotion.PromotionType
		language string
		expected string
	}{
		{
			name:     "PromotionTypeDeposit with zh-CN",
			key:      promotion.PromotionType_PromotionTypeDeposit,
			language: "zh-CN",
			expected: "充值送",
		},
		{
			name:     "PromotionTypeDeposit with en-US",
			key:      promotion.PromotionType_PromotionTypeDeposit,
			language: "en-US",
			expected: "Deposit Gift",
		},
		{
			name:     "PromotionTypeFirstDeposit with zh-CN",
			key:      promotion.PromotionType_PromotionTypeFirstDeposit,
			language: "zh-CN",
			expected: "首存送",
		},
		{
			name:     "PromotionTypeFirstDeposit with vi-VN",
			key:      promotion.PromotionType_PromotionTypeFirstDeposit,
			language: "vi-VN",
			expected: "Quà tặng tiền gửi đầu tiên",
		},
		{
			name:     "PromotionTypeRegister with ko-KR",
			key:      promotion.PromotionType_PromotionTypeRegister,
			language: "ko-KR",
			expected: "등록하고 받으세요",
		},
		{
			name:     "PromotionTypeInvite with ms-MY",
			key:      promotion.PromotionType_PromotionTypeInvite,
			language: "ms-MY",
			expected: "Mengesyorkan rakan",
		},
		{
			name:     "PromotionTypeLuckyWheel with zh-CN",
			key:      promotion.PromotionType_PromotionTypeLuckyWheel,
			language: "zh-CN",
			expected: "转盘抽奖",
		},
		{
			name:     "PromotionTypeExternal with en-US",
			key:      promotion.PromotionType_PromotionTypeExternal,
			language: "en-US",
			expected: "Activity Content",
		},
		{
			name:     "PromotionTypeSignIn with zh-CN",
			key:      promotion.PromotionType_PromotionTypeSignIn,
			language: "zh-CN",
			expected: "签到送",
		},
		{
			name:     "unsupported language returns Unknown",
			key:      promotion.PromotionType_PromotionTypeDeposit,
			language: "fr-FR",
			expected: "Unknown",
		},
		{
			name:     "unknown promotion type returns Unknown",
			key:      promotion.PromotionType(999),
			language: "zh-CN",
			expected: "Unknown",
		},
		{
			name:     "empty language returns Unknown",
			key:      promotion.PromotionType_PromotionTypeDeposit,
			language: "",
			expected: "Unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetPromotionTypeTitleByLanguage(tt.key, tt.language)
			if result != tt.expected {
				t.Errorf("GetPromotionTypeTitleByLanguage(%v, %q) = %q, want %q", tt.key, tt.language, result, tt.expected)
			}
		})
	}
}

// initLanguageInfo initializes the LanguageInfo from YAML file for testing
func initLanguageInfo(t *testing.T) {
	naturalFile := "./etc/lang/naturalLangInfo.yaml"
	file, err := os.ReadFile(naturalFile)
	if err != nil {
		t.Fatalf("failed to read language info file: %v", err)
	}

	err = yaml.Unmarshal(file, &base.LanguageInfo)
	if err != nil {
		t.Fatalf("failed to unmarshal language info: %v", err)
	}
}
