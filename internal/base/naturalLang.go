package base

import (
	"git.168tzi.com/cash/common/utils"
	"github.com/zeromicro/go-zero/core/logx"
	"gopkg.in/yaml.v3"
	"os"
)

var (
	keyFile      = "./etc/lang/naturalLangKey.yaml"
	valueFile    = "./etc/lang/naturalLangValue.yaml"
	NaturalKey   = make(utils.FieldNamesMap)
	NaturalValue = make(utils.FieldValuesMap)

	naturalFile  = "./etc/lang/naturalLangInfo.yaml"
	LanguageInfo = NaturalLanguageInfo{}
)

type NaturalLanguageInfo struct {
	ActivityTaskTitleMap  map[string]map[string]string
	ActivityTypeTitleMap  map[string]map[string]string
	PromotionTypeTitleMap map[string]map[string]string
	PromotionTypeMap      map[string]map[string]string
}

func NaturalLangInit() {
	err := NaturalKey.LoadFromFile(keyFile)
	if err != nil {
		logx.Severef("Load NaturalLang Key Error: %v", err)
		return
	}
	err = NaturalValue.LoadFromFile(valueFile)
	if err != nil {
		logx.Severef("Load NaturalLang Value Error: %v", err)
		return
	}

	file, err := os.ReadFile(naturalFile)
	if err == nil {
		err = yaml.Unmarshal(file, LanguageInfo)
		if err != nil {
			logx.Errorf("yaml.Unmarshal Error: %v", err)
		}
	} else {
		logx.Errorf("Load NaturalLanguageInfo Key Error: %v", err)
	}

	logx.Infof("NaturalLang Init Success, key: %v, value: %v", NaturalKey, NaturalValue)
}
