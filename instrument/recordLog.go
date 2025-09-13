package instrument

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"git.168tzi.com/cash/common/constant"
	"git.168tzi.com/cash/common/metadata"
	"git.168tzi.com/cash/common/mq/mqLogic"
	"git.168tzi.com/cash/common/mq/mqMsg"
	"git.168tzi.com/cash/common/protocol/opsLog"
	"git.168tzi.com/cash/promotion/internal/svc"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"net"
	"reflect"
	"strings"
)

type RecordLogContext struct {
	Origin        interface{}
	Updated       interface{}
	Action        opsLog.ActionType
	FirstModule   opsLog.FirstModule
	SecondModule  string
	ActionContent string
	RpcApi        string
	TargetUserId  int64
	PassFetch     bool
	OperatorID    int64
}

func RecordOperationLog(ctx context.Context, svc *svc.ServiceContext, context RecordLogContext) error {
	originJson, _ := json.Marshal(context.Origin)
	updatedJson, _ := json.Marshal(context.Updated)

	var oriMap, udtMap map[string]interface{}
	t := reflect.ValueOf(context.Origin)
	switch t.Kind() {
	case reflect.Slice:
	case reflect.Map:
		oriMap = context.Origin.(map[string]interface{})
		udtMap = context.Updated.(map[string]interface{})
	case reflect.Ptr:
		oriMap = StructToMapReflect(context.Origin)
		udtMap = StructToMapReflect(context.Updated)
	case reflect.Struct:
		oriMap = StructToMapReflect(context.Origin)
		udtMap = StructToMapReflect(context.Updated)
	default:
		logx.WithContext(ctx).Errorf("Origin type not support, ori: %v, udt: %v", string(originJson), string(updatedJson))
		return errors.New("origin type not support")
	}
	var ori, udt []byte
	if !context.PassFetch {
		ori, udt, _ = FetchModelDiff(oriMap, udtMap)
	} else {
		ori, udt = originJson, updatedJson
	}
	logx.WithContext(ctx).Infof("ori: %v, udt: %v, origin: %v, update: %v, oriMap: %v, udtMap: %v", string(ori), string(udt), string(originJson), string(updatedJson), oriMap, udtMap)
	//记录操作日志
	//构建ctx
	if context.OperatorID != 0 {
		ip, err := GetOutboundIP()
		var ipStr = "-"
		if err != nil {
			logx.WithContext(ctx).Errorf("GetOutboundIP error: %v", err)
		} else {
			ipStr = ip.String()
		}

		metadataMap := map[string]interface{}{
			constant.OperatorID: fmt.Sprintf("%d", context.OperatorID),
			constant.OperatorIP: ipStr,
			constant.HttpPath:   "promotion/lucky_wheel/auto_lottery/recordLog",
		}
		ctx = metadata.SetIncomingContextMetadataMap(ctx, metadataMap)
	}

	params := &mqLogic.LogInfoParams{
		Ctx:               ctx,
		Bk:                svc.Kafka,
		FirstModule:       int32(context.FirstModule),
		SecondModule:      context.SecondModule,
		ActionType:        int32(context.Action),
		ActionContent:     context.ActionContent,
		OriginJson:        ori,
		UpdatedJson:       udt,
		CrrRpcApi:         context.RpcApi,
		DownStreamRpcApis: nil,
		OpsLogInfoExtra:   mqMsg.OpsLogInfoExtra{CompleteOriginal: originJson, CompleteUpdated: updatedJson},
	}

	err := mqLogic.NewLogInfo(params).RecordOperationLog(context.TargetUserId)
	logx.WithContext(ctx).Errorf("record log error:%v, target: %d", err, context.TargetUserId)
	return err
}

func StructToMapReflectOld(obj interface{}) map[string]interface{} {
	if obj == nil {
		return make(map[string]interface{})
	}
	result := make(map[string]interface{})
	val := reflect.ValueOf(obj)
	typ := reflect.TypeOf(obj)

	// 只有结构体才能转换
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
		typ = typ.Elem()
	}

	// 遍历所有字段
	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)    // 获取字段信息
		if field.PkgPath != "" { // 过滤私有字段
			continue
		}
		if val.Field(i).Type() == reflect.TypeOf(decimal.Decimal{}) {
			result[field.Name] = val.Field(i).Interface().(decimal.Decimal).String()
		} else {
			result[field.Name] = val.Field(i).Interface()
		}
	}

	return result
}

func StructToMapReflect(obj interface{}) map[string]interface{} {
	if obj == nil {
		return make(map[string]interface{})
	}

	result := make(map[string]interface{})
	val := reflect.ValueOf(obj)
	typ := reflect.TypeOf(obj)

	// 处理指针
	if val.Kind() == reflect.Ptr {
		if val.IsNil() {
			return result
		}
		val = val.Elem()
		typ = typ.Elem()
	}

	if val.Kind() != reflect.Struct {
		return result
	}

	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		if field.PkgPath != "" { // 跳过私有字段
			continue
		}

		fv := val.Field(i)

		switch fv.Kind() {
		case reflect.Struct:
			if fv.Type() == reflect.TypeOf(decimal.Decimal{}) {
				result[field.Name] = fv.Interface().(decimal.Decimal).String()
			} else if strings.HasPrefix(fv.Type().String(), "datatypes.JSONType") {
				// 转成 JSON → map
				if m, err := json.Marshal(fv.Interface()); err == nil {
					var data interface{}
					if err := json.Unmarshal(m, &data); err == nil {
						result[field.Name] = data
					} else {
						result[field.Name] = fv.Interface()
					}
				} else {
					result[field.Name] = fv.Interface()
				}
			} else {
				result[field.Name] = StructToMapReflect(fv.Interface())
			}
		case reflect.Ptr:
			if !fv.IsNil() {
				result[field.Name] = StructToMapReflect(fv.Interface())
			} else {
				result[field.Name] = nil
			}
		case reflect.Slice, reflect.Array:
			arrResult := make([]interface{}, fv.Len())
			for j := 0; j < fv.Len(); j++ {
				elem := fv.Index(j)
				switch elem.Kind() {
				case reflect.Struct:
					if elem.Type() == reflect.TypeOf(decimal.Decimal{}) {
						arrResult[j] = elem.Interface().(decimal.Decimal).String()
					} else {
						arrResult[j] = StructToMapReflect(elem.Interface())
					}
				case reflect.Ptr:
					if !elem.IsNil() {
						arrResult[j] = StructToMapReflect(elem.Interface())
					} else {
						arrResult[j] = nil
					}
				default:
					arrResult[j] = elem.Interface()
				}
			}
			result[field.Name] = arrResult
		default:
			result[field.Name] = fv.Interface()
		}
	}

	return result
}

func GetOutboundIP() (net.IP, error) {
	// 这里随便拨个 UDP，不会真的发出去
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP, nil
}
