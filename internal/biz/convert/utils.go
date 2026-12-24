package convert

import "time"

// ProtoIgnoreFields 定义 Proto 运行时生成字段，做结构差异比较时需要跳过。
var ProtoIgnoreFields = []string{"state", "sizeCache", "unknownFields"}

// TimeToString 保留原查询结果中的时区和小数秒，未赋值的时间保持为空。
func TimeToString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}
