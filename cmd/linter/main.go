package main

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/singlechecker"
	"golang.org/x/tools/go/types/typeutil"
)

var analyzer = &analysis.Analyzer{
	Name: "forbiddenexit",
	Doc:  "reports panic and calls to log.Fatal or os.Exit outside the main function",
	Run:  run,
}

func main() {
	singlechecker.Main(analyzer)
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		ast.PreorderStack(file, nil, func(node ast.Node, ancestors []ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch callee := typeutil.Callee(pass.TypesInfo, call).(type) {
			case *types.Builtin:
				if callee.Name() == "panic" {
					pass.Reportf(call.Pos(), "do not call panic")
				}
			case *types.Func:
				name := callee.FullName()
				if (name == "log.Fatal" || name == "os.Exit") && !inMain(pass.Pkg.Name(), ancestors) {
					pass.Reportf(call.Pos(), "do not call %s outside main", name)
				}
			}
			return true
		})
	}
	return nil, nil
}

func inMain(pkg string, ancestors []ast.Node) bool {
	if pkg != "main" {
		return false
	}
	for i := len(ancestors) - 1; i >= 0; i-- {
		switch fn := ancestors[i].(type) {
		case *ast.FuncLit:
			return false
		case *ast.FuncDecl:
			return fn.Recv == nil && fn.Name.Name == "main"
		}
	}
	return false
}
