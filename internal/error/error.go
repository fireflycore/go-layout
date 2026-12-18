package ierror

import (
	"github.com/fireflycore/go-micro/werror"
	"google.golang.org/grpc/codes"
)

// DemoNotFound 表示目标记录不存在或已被软删除。
var DemoNotFound = werror.Definition{
	Code:    codes.NotFound,
	Domain:  "acme.demo",
	Reason:  "DEMO_NOT_FOUND",
	Message: "示例记录不存在或已删除",
}
