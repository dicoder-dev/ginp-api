package templates

import (
	"ginp-api/pkg/gencode/gen"
	"ginp-api/pkg/gencode/genfunc"
	"os"
	"testing"
)

// 快速将现有的文件做成模板文件
func TestReplace(t *testing.T) {
	// 该测试会触碰实体/控制器等生成路径，默认跳过，避免 go test ./... 污染工作区
	// 需要执行时：RUN_GENCODE_TESTS=1 go test ./cmd/gencode/templates/ -run TestReplace -v
	if os.Getenv("RUN_GENCODE_TESTS") == "" {
		t.Skip("模板生成测试默认跳过；如需执行请设置 RUN_GENCODE_TESTS=1")
	}

	demoEntityLineName := "demo_table"
	demoEntityBigName := "DemoTable"
	demoPackageName := "demotable"

	demoApiBigName := "DemoAddApi"
	demoApiLineName := "demo_add_api"

	replaceData := map[string]string{
		demoEntityLineName: genfunc.ReplaceLineName,
		demoEntityBigName:  genfunc.ReplaceEntityName,
		demoPackageName:    genfunc.ReplacePackageName,
		demoApiBigName:     genfunc.ReplaceApiNameBig,
		demoApiLineName:    genfunc.ReplaceApiNameLine,
	}

	//1.开始生成：entity文件
	tPathEntity := genfunc.TemplatePathEntity()
	oPathEntity := genfunc.PathEntity(demoEntityLineName)
	gen.ReplaceAndWriteTemplate(oPathEntity, tPathEntity, replaceData)

	//2.开始生成：router文件
	tPathRouter := genfunc.TemplatePathRouter()
	oPathRouter := genfunc.PathRouter(demoEntityLineName)
	gen.ReplaceAndWriteTemplate(oPathRouter, tPathRouter, replaceData)

	//3.开始生成：controller文件
	tPathController := genfunc.TemplatePathController()
	oPathController := genfunc.PathController(demoEntityLineName)
	gen.ReplaceAndWriteTemplate(oPathController, tPathController, replaceData)

	//4.开始生成：service文件
	tPathService := genfunc.TemplatePathService()
	oPathService := genfunc.PathService(demoEntityLineName)
	gen.ReplaceAndWriteTemplate(oPathService, tPathService, replaceData)

	//5.开始生成：model文件
	tPathRepository := genfunc.TemplatePathModel()
	oPathRepository := genfunc.PathModel(demoEntityLineName)
	gen.ReplaceAndWriteTemplate(oPathRepository, tPathRepository, replaceData)

	//6.开始生成：api文件
	// tPathApi := genfunc.TemplatePathAddApi()
	// oPathApi := genfunc.PathAddApi(demoEntityLineName, demoApiLineName)
	// println(oPathApi + "\n" + tPathApi)
	// gen.ReplaceAndWriteTemplate(oPathApi, tPathApi, replaceData)
}
