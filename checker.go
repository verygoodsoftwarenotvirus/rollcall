package rollcall

import (
	"fmt"
	"go/ast"
	"go/token"
	"log"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hashicorp/go-multierror"
	"golang.org/x/tools/go/packages"
)

const (
	// PatternTypeFunctionCallArgs checks struct usage in function call arguments (e.g., querier.Method(ctx, db, &Params{})).
	PatternTypeFunctionCallArgs = "function_call_args"
	// PatternTypeStructLiterals checks struct usage in struct literals (e.g., return &SomeType{}).
	PatternTypeStructLiterals = "struct_literals"
)

// CheckConfig defines a single struct completeness check.
type CheckConfig struct {
	TypeFilter      func(string) bool
	SourcePkg       string
	PatternType     string
	TargetFieldName string
	Description     string
	TargetPkgs      []string
}

// Checker runs struct completeness checks against Go packages.
type Checker struct {
	ModulePath string
	Verbose    bool
}

// fileWithPath pairs an AST file with its path for error reporting.
type fileWithPath struct {
	file *ast.File
	path string
}

// Run executes all configured checks and returns any errors found.
func (c *Checker) Run(configs []*CheckConfig) error {
	var errors *multierror.Error
	var totalCount int
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, config := range configs {
		for _, targetPkg := range config.TargetPkgs {
			wg.Go(func() {
				count, pkgErr := c.comparePackages(config, targetPkg)
				mu.Lock()
				totalCount += count
				if pkgErr != nil {
					errors = multierror.Append(errors, pkgErr)
				}
				mu.Unlock()
			})
		}
	}
	wg.Wait()

	log.Printf("Checked %d struct(s) total", totalCount)

	return errors.ErrorOrNil()
}

func (c *Checker) sourceImportPath(relativePath string) string {
	return c.ModulePath + "/" + relativePath
}

// loadPackageAST loads a package by import path and returns its non-test AST files with paths and FileSet.
func (c *Checker) loadPackageAST(importPath string) ([]fileWithPath, *token.FileSet, error) {
	cfg := &packages.Config{
		Mode:  packages.NeedSyntax | packages.NeedFiles | packages.NeedCompiledGoFiles,
		Tests: false,
	}
	pkgs, err := packages.Load(cfg, importPath)
	if err != nil {
		return nil, nil, fmt.Errorf("loading package %s: %w", importPath, err)
	}
	if len(pkgs) == 0 {
		return nil, nil, fmt.Errorf("no packages found for %s", importPath)
	}
	if len(pkgs) > 1 {
		return nil, nil, fmt.Errorf("multiple packages found for %s (consider build tags)", importPath)
	}
	pkg := pkgs[0]

	pathToFile := make(map[string]*ast.File)
	for _, f := range pkg.Syntax {
		if f != nil {
			pathToFile[pkg.Fset.Position(f.Pos()).Filename] = f
		}
	}

	var result []fileWithPath
	for _, fullPath := range pkg.CompiledGoFiles {
		if strings.HasSuffix(filepath.Base(fullPath), "_test.go") {
			continue
		}
		f := pathToFile[fullPath]
		if f == nil {
			continue
		}
		result = append(result, fileWithPath{file: f, path: fullPath})
	}
	return result, pkg.Fset, nil
}

func (c *Checker) fetchTypesForPackage(pkg string, nameFilter func(string) bool) map[string]*ast.StructType {
	importPath := c.sourceImportPath(pkg)
	filesWithPath, _, err := c.loadPackageAST(importPath)
	if err != nil {
		log.Fatalf("failed to parse package: %v", err)
	}
	if len(filesWithPath) == 0 {
		return nil
	}

	foundTypes := map[string]*ast.StructType{}
	for _, fwp := range filesWithPath {
		ast.Inspect(fwp.file, func(n ast.Node) bool {
			switch t := n.(type) {
			case *ast.TypeSpec:
				if structType, ok := t.Type.(*ast.StructType); ok && nameFilter(t.Name.Name) {
					foundTypes[t.Name.Name] = structType
				}
			}
			return true
		})
	}

	return foundTypes
}

func (c *Checker) comparePackages(config *CheckConfig, auxPackage string) (int, error) {
	paramTypes := c.fetchTypesForPackage(config.SourcePkg, config.TypeFilter)
	srcImportPath := c.sourceImportPath(config.SourcePkg)

	filesWithPath, fileset, err := c.loadPackageAST(c.sourceImportPath(auxPackage))
	if err != nil {
		log.Fatalf("failed to parse package: %v", err)
	}

	errors := &multierror.Error{}
	structCount := 0

	var count int
	for _, fwp := range filesWithPath {
		importMap := BuildImportMap(fwp.file)
		ast.Inspect(fwp.file, func(n ast.Node) bool {
			switch config.PatternType {
			case PatternTypeFunctionCallArgs:
				if et, ok := n.(*ast.CallExpr); ok {
					count, err = checkFunctionCallArgs(et, paramTypes, fwp.path, config.TargetFieldName, fileset, srcImportPath, importMap)
					structCount += count
					if err != nil {
						errors = multierror.Append(errors, err)
					}
				}
			case PatternTypeStructLiterals:
				if cl, ok := n.(*ast.CompositeLit); ok {
					count, err = checkStructLiteral(cl, paramTypes, fwp.path, fileset, srcImportPath, importMap)
					structCount += count
					if err != nil {
						errors = multierror.Append(errors, err)
					}
				}
			default:
				if et, ok := n.(*ast.CallExpr); ok {
					count, err = checkFunctionCallArgs(et, paramTypes, fwp.path, config.TargetFieldName, fileset, srcImportPath, importMap)
					structCount += count
					if err != nil {
						errors = multierror.Append(errors, err)
					}
				}
				if cl, ok := n.(*ast.CompositeLit); ok {
					count, err = checkStructLiteral(cl, paramTypes, fwp.path, fileset, srcImportPath, importMap)
					structCount += count
					if err != nil {
						errors = multierror.Append(errors, err)
					}
				}
			}
			return true
		})
	}

	return structCount, errors.ErrorOrNil()
}

func checkFunctionCallArgs(et *ast.CallExpr, paramTypes map[string]*ast.StructType, fileName, targetFieldName string, fileset *token.FileSet, srcImportPath string, importMap map[string]string) (int, error) {
	if targetFieldName == "" {
		return 0, nil
	}

	switch ft := et.Fun.(type) {
	case *ast.SelectorExpr:
		if ftIdent, ok := ft.X.(*ast.SelectorExpr); ok {
			if ftIdent.Sel.Name == targetFieldName {
				if len(et.Args) == 3 {
					thirdParam := et.Args[2]
					if ue, isUE := thirdParam.(*ast.UnaryExpr); isUE {
						if se, isSE := ue.X.(*ast.CompositeLit); isSE {
							return checkCompositeFields(se, paramTypes, fileName, fileset, srcImportPath, importMap)
						}
					}
				}
			}
		}
	}
	return 0, nil
}

func checkStructLiteral(cl *ast.CompositeLit, paramTypes map[string]*ast.StructType, fileName string, fileset *token.FileSet, srcImportPath string, importMap map[string]string) (int, error) {
	return checkCompositeFields(cl, paramTypes, fileName, fileset, srcImportPath, importMap)
}

func checkCompositeFields(se *ast.CompositeLit, paramTypes map[string]*ast.StructType, fileName string, fileset *token.FileSet, srcImportPath string, importMap map[string]string) (int, error) {
	var errors *multierror.Error
	pos := fileset.Position(se.Pos())
	lineNum := pos.Line
	structCount := 0

	if tt, isType := se.Type.(*ast.SelectorExpr); isType {
		if pkgIdent, ok := tt.X.(*ast.Ident); ok {
			importPath, found := importMap[pkgIdent.Name]
			if !found {
				return 0, nil
			}
			if importPath != srcImportPath {
				return 0, nil
			}
		}

		lookup := tt.Sel.Name
		if fieldDef, present := paramTypes[lookup]; present {
			structCount = 1
			fieldsUsed := map[string]string{}
			for _, el := range se.Elts {
				if kv, isKV := el.(*ast.KeyValueExpr); isKV {
					if ident, isIdent := kv.Key.(*ast.Ident); isIdent {
						fieldsUsed[ident.Name] = ""
					}
				}
			}

			structsForField := GetStructFields(fieldDef)
			for fieldName := range structsForField {
				if _, used := fieldsUsed[fieldName]; !used {
					errors = multierror.Append(errors, fmt.Errorf("field %s not used in %s in %s:%d", fieldName, lookup, fileName, lineNum))
				}
			}
		}
	}

	var isIdent bool
	if ident, isIdentType := se.Type.(*ast.Ident); isIdentType {
		lookup := ident.Name
		if fieldDef, present := paramTypes[lookup]; present {
			structCount = 1
			fieldsUsed := map[string]string{}
			for _, el := range se.Elts {
				if kv, isKV := el.(*ast.KeyValueExpr); isKV {
					var identKey *ast.Ident
					if identKey, isIdent = kv.Key.(*ast.Ident); isIdent {
						fieldsUsed[identKey.Name] = ""
					}
				}
			}

			structsForField := GetStructFields(fieldDef)
			for fieldName := range structsForField {
				if _, used := fieldsUsed[fieldName]; !used {
					errors = multierror.Append(errors, fmt.Errorf("field %s not used in %s in %s:%d", fieldName, lookup, fileName, lineNum))
				}
			}
		}
	}

	return structCount, errors.ErrorOrNil()
}
