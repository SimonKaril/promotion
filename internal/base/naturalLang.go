package base

import (
	"git.168tzi.com/cash/common/utils"
	"github.com/zeromicro/go-zero/core/logx"
)

var (
	keyFile      = "../etc/lang/naturalLangKey.yaml"
	valueFile    = "../etc/lang/naturalLangValue.yaml"
	NaturalKey   = make(utils.FieldNamesMap)
	NaturalValue = make(utils.FieldValuesMap)
)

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
	logx.Infof("NaturalLang Init Success, key: %v, value: %v", NaturalKey, NaturalValue)
}
