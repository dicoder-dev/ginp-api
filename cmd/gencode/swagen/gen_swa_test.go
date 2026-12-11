// Package swagen
// @Author: zhangdi
// @File: gen_swa_test
// @Version: 1.0.0
// @Date: 2023/10/30 16:18
package swagen

import (
	"fmt"
	"ginp-api/internal/gapi/router"
	"os"
	"testing"
)

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
}

func TestTypeParse(t *testing.T) {
	//infos := GetStructSchemaInfo(User{})
	//println(infos)
}

func TestGenSwagger(t *testing.T) {
	// 该测试会在包目录下生成 static/docs/swagger.yaml，默认跳过，避免污染工作区
	// 需要执行时：RUN_GENCODE_TESTS=1 go test ./cmd/gencode/swagen/ -run TestGenSwagger -v
	if os.Getenv("RUN_GENCODE_TESTS") == "" {
		t.Skip("swagger 生成测试默认跳过；如需执行请设置 RUN_GENCODE_TESTS=1")
	}

	s := NewSwaGen(SwaggerInfo{
		Host:        "/",
		Title:       "api docs --2023",
		Version:     "2.0",
		Description: "测试",
	})

	s.AddApis(router.GetAllRouter())

	err := s.Save("")
	if err != nil {
		fmt.Println("initSwagger error :" + err.Error())
		return
	}
}
