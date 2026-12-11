package script

import (
	"ginp-api/cmd/gencode/desc"
	"os"
	"testing"
)

func TestBatchCrud(t *testing.T) {
	// 该测试会真实生成代码并写入仓库，默认跳过，避免 go test ./... 污染工作区
	// 需要执行时：RUN_GENCODE_TESTS=1 go test ./cmd/gencode/scripts/ -run TestBatchCrud -v
	if os.Getenv("RUN_GENCODE_TESTS") == "" {
		t.Skip("代码生成测试默认跳过；如需执行请设置 RUN_GENCODE_TESTS=1")
	}

	// 测试实体列表
	entities := []string{
		"TestEntity1",
		"TestEntity2",
		"TestEntity3",
	}

	// 调用批量生成函数
	desc.GenBatchCrud(entities)
}
