package archtest

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "github.com/xgbt/jade"

// TestLayerDependencies 用 AST 强制分层依赖边界，防止某个包图省事直接跨层引用。
func TestLayerDependencies(t *testing.T) {
	rules := []struct {
		dir                string
		forbidInternal     []string
		forbidExternalDeps []string
	}{
		{
			dir:            "service",
			forbidInternal: []string{"internal/data", "internal/server", "internal/conf", "internal/agent"},
			// service 只做 DTO ↔ DO 转换，不接触存储实体或 AI 组件。
			forbidExternalDeps: []string{"github.com/cloudwego/eino", "entgo.io/ent"},
		},
		{
			dir:            "biz",
			forbidInternal: []string{"internal/service", "internal/data", "internal/server", "internal/conf", "internal/agent"},
			// biz 保持纯领域：不直接依赖模型 SDK、ORM 或数据库驱动。
			forbidExternalDeps: []string{
				"github.com/cloudwego/eino",
				"entgo.io/ent",
				"github.com/go-sql-driver/mysql",
				"modernc.org/sqlite",
				"github.com/jackc/pgx",
			},
		},
		{
			dir:            "data",
			forbidInternal: []string{"internal/service", "internal/server", "internal/agent", "api/"},
			forbidExternalDeps: []string{
				"github.com/cloudwego/eino",
			},
		},
		{
			dir:            "agent",
			forbidInternal: []string{"internal/service", "internal/data", "internal/server"},
		},
	}

	for _, rule := range rules {
		imports := collectImports(t, filepath.Join("..", rule.dir))
		for _, imp := range sortedKeys(imports) {
			rel, isModule := strings.CutPrefix(imp, modulePath+"/")
			for _, forbidden := range rule.forbidInternal {
				if isModule && strings.HasPrefix(rel, forbidden) {
					t.Errorf("%s must not import %s (%s)", rule.dir, imp, imports[imp])
				}
			}
			for _, forbidden := range rule.forbidExternalDeps {
				if strings.HasPrefix(imp, forbidden) {
					t.Errorf("%s must not import %s (%s)", rule.dir, imp, imports[imp])
				}
			}
		}
	}
}

// collectImports 返回目录下非测试 Go 文件导入的包路径 → 首个引用它的文件。
func collectImports(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	imports := make(map[string]string)
	fset := token.NewFileSet()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", path, err)
			}
			if _, exists := imports[imp]; !exists {
				imports[imp] = path
			}
		}
	}
	return imports
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
