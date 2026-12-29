// Package archtest 用 AST 解析校验 jade 的分层依赖边界与转换函数归属。
package archtest

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// directGoFiles 返回目录下直接归属该包的非测试 Go 文件（不递归进 ent 等子包）。
func directGoFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("glob %s: %v", dir, err)
	}
	var files []string
	for _, path := range entries {
		if !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
	}
	if len(files) == 0 {
		t.Fatalf("no non-test Go files found in %s", dir)
	}
	return files
}

// imports 返回文件声明的全部导入路径。
func imports(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	paths := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		paths = append(paths, strings.Trim(spec.Path.Value, `"`))
	}
	return paths
}

// assertNoImports 断言目录下所有文件都不导入 forbidden 中的前缀。
func assertNoImports(t *testing.T, dir string, forbidden map[string]string) {
	t.Helper()
	for _, file := range directGoFiles(t, dir) {
		for _, imp := range imports(t, file) {
			for prefix, reason := range forbidden {
				if strings.HasPrefix(imp, prefix) {
					t.Errorf("%s 导入了 %q：%s", file, imp, reason)
				}
			}
		}
	}
}

// TestBizHasNoConversionOrOuterDependencies 守住 biz 层只依赖领域对象：
// 不能导入 data/ent/service/server 或持久化驱动，api 仅允许在 fitness_types.go
// 里用于 error reason 枚举。
func TestBizHasNoConversionOrOuterDependencies(t *testing.T) {
	assertNoImports(t, "../biz", map[string]string{
		"github.com/xgbt/jade/internal/data":    "biz 不能依赖 data 层或 PO",
		"github.com/xgbt/jade/internal/service": "biz 不能依赖 service 层",
		"github.com/xgbt/jade/internal/server":  "biz 不能依赖 server 层",
		"entgo.io/ent":                          "biz 不能接触 Ent PO",
		"github.com/jackc/pgx":                  "biz 不能接触数据库驱动",
		"database/sql":                          "biz 不能接触数据库驱动",
		"google.golang.org/grpc":                "biz 不能接触传输层",
	})

	for _, file := range directGoFiles(t, "../biz") {
		if filepath.Base(file) == "fitness_types.go" {
			continue
		}
		for _, imp := range imports(t, file) {
			if strings.HasPrefix(imp, "github.com/xgbt/jade/api/") {
				t.Errorf("%s 导入了 DTO 包 %q：biz 只允许在 error reason 枚举处引用 api", file, imp)
			}
		}
	}
}

// TestServiceOwnsDTOConversion 守住 service 层只做 DTO ↔ DO 适配，不碰 data / PO。
func TestServiceOwnsDTOConversion(t *testing.T) {
	assertNoImports(t, "../service", map[string]string{
		"github.com/xgbt/jade/internal/data":   "service 不能依赖 data 层或 PO",
		"github.com/xgbt/jade/internal/server": "service 不能依赖 server 层",
		"entgo.io/ent":                         "service 不能接触 Ent PO",
		"github.com/jackc/pgx":                 "service 不能接触数据库驱动",
		"database/sql":                         "service 不能接触数据库驱动",
	})
}

// TestDataOwnsPOConversion 守住 data 层只做 PO ↔ DO 适配，不接触 DTO。
func TestDataOwnsPOConversion(t *testing.T) {
	assertNoImports(t, "../data", map[string]string{
		"github.com/xgbt/jade/api/":             "data 不能依赖 DTO 包",
		"github.com/xgbt/jade/internal/service": "data 不能依赖 service 层",
		"github.com/xgbt/jade/internal/server":  "data 不能依赖 server 层",
	})
}
