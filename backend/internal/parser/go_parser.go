package parser

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	goparser "go/parser"
	"go/token"
	"path"
	"strings"
)

type ParsedFile struct {
	PackageName string         `json:"package_name"`
	Imports     []ParsedImport `json:"imports"`
	Symbols     []ParsedSymbol `json:"symbols"`
	Calls       []ParsedCall   `json:"calls"`
}

type ParsedImport struct {
	Alias string `json:"alias,omitempty"`
	Path  string `json:"path"`
}

type ParsedSymbol struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Receiver    string `json:"receiver,omitempty"`
	Signature   string `json:"signature,omitempty"`
	StartLine   int    `json:"start_line"`
	EndLine     int    `json:"end_line"`
	StartOffset int    `json:"start_offset"`
	EndOffset   int    `json:"end_offset"`
}

type ParsedCall struct {
	CallerName     string `json:"caller_name"`
	CallerReceiver string `json:"caller_receiver,omitempty"`

	CalleeName   string `json:"callee_name"`
	Receiver     string `json:"receiver,omitempty"`
	ReceiverType string `json:"receiver_type,omitempty"`

	StartLine   int `json:"start_line"`
	StartOffset int `json:"start_offset"`
	EndOffset   int `json:"end_offset"`
}

type SourceFile struct {
	FilePath string
	Source   string
}

type ParseError struct {
	FilePath string
	Err      error
}

func (e ParseError) Error() string {
	return fmt.Sprintf("failed to parse %s: %v", e.FilePath, e.Err)
}

type parsedASTFile struct {
	sourceFile SourceFile
	fset       *token.FileSet
	file       *ast.File
}

// ParseGoFile preserves the existing single-file parser API.
func ParseGoFile(filename string, source string) (*ParsedFile, error) {
	parsedFiles, parseErrors := ParseGoFiles([]SourceFile{
		{
			FilePath: filename,
			Source:   source,
		},
	})

	if len(parseErrors) > 0 {
		return nil, parseErrors[0]
	}

	if len(parsedFiles) == 0 {
		return nil, fmt.Errorf("no parsed result for %s", filename)
	}

	return parsedFiles[0].Parsed, nil
}

// ParseGoFiles parses multiple Go files together.
//
// It builds package-level indexes for:
// 1. Function return types.
// 2. Struct field types.
//
// These indexes allow cross-file constructor and nested receiver
// type inference within the same package.
func ParseGoFiles(files []SourceFile) ([]ParsedSourceFile, []ParseError) {
	parsedASTFiles := make([]parsedASTFile, 0, len(files))
	parseErrors := make([]ParseError, 0)

	// First pass: parse ASTs and build package-level indexes.
	packageReturnTypes := make(map[string]map[string]string)
	packageStructFieldTypes := make(map[string]map[string]map[string]string)

	for _, sourceFile := range files {
		fset := token.NewFileSet()

		file, err := goparser.ParseFile(
			fset,
			sourceFile.FilePath,
			sourceFile.Source,
			goparser.ParseComments,
		)
		if err != nil {
			parseErrors = append(parseErrors, ParseError{
				FilePath: sourceFile.FilePath,
				Err:      err,
			})
			continue
		}

		parsedASTFiles = append(parsedASTFiles, parsedASTFile{
			sourceFile: sourceFile,
			fset:       fset,
			file:       file,
		})

		packageKey := getSourcePackageKey(sourceFile.FilePath, file.Name.Name)

		if packageStructFieldTypes[packageKey] == nil {
			packageStructFieldTypes[packageKey] = make(map[string]map[string]string)
		}

		// Collect struct field types across all files in this package.
		for _, declaration := range file.Decls {
			genDecl, ok := declaration.(*ast.GenDecl)
			if !ok {
				continue
			}

			for _, spec := range genDecl.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}

				structType, ok := typeSpec.Type.(*ast.StructType)
				if !ok {
					continue
				}

				fields := make(map[string]string)

				for _, field := range structType.Fields.List {
					fieldType := getExpressionType(field.Type)
					if fieldType == "" {
						continue
					}

					for _, name := range field.Names {
						fields[name.Name] = fieldType
					}
				}

				packageStructFieldTypes[packageKey][typeSpec.Name.Name] = fields
			}
		}

		if packageReturnTypes[packageKey] == nil {
			packageReturnTypes[packageKey] = make(map[string]string)
		}

		// Collect function return types.
		for _, declaration := range file.Decls {
			decl, ok := declaration.(*ast.FuncDecl)
			if !ok || decl.Recv != nil || decl.Type.Results == nil {
				continue
			}

			if len(decl.Type.Results.List) == 0 {
				continue
			}

			returnType := getExpressionType(decl.Type.Results.List[0].Type)

			if returnType != "" {
				packageReturnTypes[packageKey][decl.Name.Name] = returnType
			}
		}
	}

	// Second pass: extract symbols and calls using shared indexes.
	parsedSourceFiles := make([]ParsedSourceFile, 0, len(parsedASTFiles))

	for _, parsedAST := range parsedASTFiles {
		packageKey := getSourcePackageKey(
			parsedAST.sourceFile.FilePath,
			parsedAST.file.Name.Name,
		)

		functionReturnTypes := packageReturnTypes[packageKey]
		structFieldTypes := packageStructFieldTypes[packageKey]

		parsed, err := extractParsedFile(
			parsedAST.fset,
			parsedAST.file,
			functionReturnTypes,
			structFieldTypes,
		)
		if err != nil {
			parseErrors = append(parseErrors, ParseError{
				FilePath: parsedAST.sourceFile.FilePath,
				Err:      err,
			})
			continue
		}

		parsedSourceFiles = append(parsedSourceFiles, ParsedSourceFile{
			FilePath: parsedAST.sourceFile.FilePath,
			Parsed:   parsed,
		})
	}

	return parsedSourceFiles, parseErrors
}

func getSourcePackageKey(filePath string, packageName string) string {
	return path.Dir(filePath) + ":" + packageName
}

func extractParsedFile(
	fset *token.FileSet,
	file *ast.File,
	functionReturnTypes map[string]string,
	structFieldTypes map[string]map[string]string,
) (*ParsedFile, error) {
	result := &ParsedFile{
		PackageName: file.Name.Name,
		Imports:     make([]ParsedImport, 0),
		Symbols:     make([]ParsedSymbol, 0),
		Calls:       make([]ParsedCall, 0),
	}

	// Extract imports.
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)

		parsedImport := ParsedImport{
			Path: importPath,
		}

		if imp.Name != nil {
			parsedImport.Alias = imp.Name.Name
		}

		result.Imports = append(result.Imports, parsedImport)
	}

	// Extract symbols and calls.
	for _, declaration := range file.Decls {
		switch decl := declaration.(type) {

		case *ast.FuncDecl:
			kind := "function"
			receiver := ""

			if decl.Recv != nil && len(decl.Recv.List) > 0 {
				kind = "method"
				receiver = getReceiverName(decl.Recv.List[0].Type)
			}

			result.Symbols = append(result.Symbols, ParsedSymbol{
				Name:        decl.Name.Name,
				Kind:        kind,
				Receiver:    receiver,
				Signature:   formatNode(fset, decl.Type),
				StartLine:   fset.Position(decl.Pos()).Line,
				EndLine:     fset.Position(decl.End()).Line,
				StartOffset: fset.Position(decl.Pos()).Offset,
				EndOffset:   fset.Position(decl.End()).Offset,
			})

			if decl.Body == nil {
				continue
			}

			variableTypes := make(map[string]string)

			if decl.Recv != nil {
				addFieldTypes(variableTypes, decl.Recv)
			}

			if decl.Type.Params != nil {
				addFieldTypes(variableTypes, decl.Type.Params)
			}

			ast.Inspect(decl.Body, func(node ast.Node) bool {
				switch n := node.(type) {

				case *ast.DeclStmt:
					genDecl, ok := n.Decl.(*ast.GenDecl)
					if !ok {
						break
					}

					for _, spec := range genDecl.Specs {
						valueSpec, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}

						for i, name := range valueSpec.Names {
							typeName := ""

							if valueSpec.Type != nil {
								typeName = getExpressionType(valueSpec.Type)
							} else if i < len(valueSpec.Values) {
								typeName = inferExpressionType(
									valueSpec.Values[i],
									functionReturnTypes,
								)
							}

							if typeName != "" {
								variableTypes[name.Name] = typeName
							}
						}
					}

				case *ast.AssignStmt:
					if n.Tok != token.DEFINE && n.Tok != token.ASSIGN {
						break
					}

					for i, lhs := range n.Lhs {
						ident, ok := lhs.(*ast.Ident)
						if !ok || i >= len(n.Rhs) {
							continue
						}

						typeName := inferExpressionType(
							n.Rhs[i],
							functionReturnTypes,
						)

						if typeName != "" {
							variableTypes[ident.Name] = typeName
						}
					}

				case *ast.CallExpr:
					callPosition := fset.Position(n.Pos())
					callEndPosition := fset.Position(n.End())

					parsedCall := ParsedCall{
						CallerName:     decl.Name.Name,
						CallerReceiver: receiver,
						StartLine:      callPosition.Line,
						StartOffset:    callPosition.Offset,
						EndOffset:      callEndPosition.Offset,
					}

					switch function := n.Fun.(type) {

					case *ast.Ident:
						parsedCall.CalleeName = function.Name

					case *ast.SelectorExpr:
						parsedCall.CalleeName = function.Sel.Name

						receiverName, receiverType := resolveReceiverType(
							function.X,
							variableTypes,
							structFieldTypes,
						)

						parsedCall.Receiver = receiverName
						parsedCall.ReceiverType = receiverType
					}

					if parsedCall.CalleeName != "" {
						result.Calls = append(result.Calls, parsedCall)
					}
				}

				return true
			})

		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				typeSpec, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}

				kind := ""

				switch typeSpec.Type.(type) {
				case *ast.StructType:
					kind = "struct"
				case *ast.InterfaceType:
					kind = "interface"
				default:
					continue
				}

				result.Symbols = append(result.Symbols, ParsedSymbol{
					Name:        typeSpec.Name.Name,
					Kind:        kind,
					Signature:   formatNode(fset, typeSpec.Type),
					StartLine:   fset.Position(typeSpec.Pos()).Line,
					EndLine:     fset.Position(typeSpec.End()).Line,
					StartOffset: fset.Position(typeSpec.Pos()).Offset,
					EndOffset:   fset.Position(typeSpec.End()).Offset,
				})
			}
		}
	}

	return result, nil
}

func inferExpressionType(
	expr ast.Expr,
	functionReturnTypes map[string]string,
) string {
	switch value := expr.(type) {

	case *ast.CallExpr:
		if ident, ok := value.Fun.(*ast.Ident); ok {
			return functionReturnTypes[ident.Name]
		}

		return ""

	case *ast.CompositeLit:
		return getExpressionType(value.Type)

	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return getExpressionType(value.X)
		}
	}

	return getExpressionType(expr)
}

func addFieldTypes(variableTypes map[string]string, fields *ast.FieldList) {
	if fields == nil {
		return
	}

	for _, field := range fields.List {
		typeName := getExpressionType(field.Type)
		if typeName == "" {
			continue
		}

		for _, name := range field.Names {
			variableTypes[name.Name] = typeName
		}
	}
}

// resolveReceiverType resolves the type of a receiver expression.
//
// Examples:
//
//	h              -> Handler
//	h.service      -> Service
//	s.repo         -> Repository
//
// The returned receiver name is the root identifier. This preserves
// package-alias detection for expressions such as pkg.Function().
func resolveReceiverType(
	expr ast.Expr,
	variableTypes map[string]string,
	structFieldTypes map[string]map[string]string,
) (string, string) {
	switch value := expr.(type) {

	case *ast.Ident:
		return value.Name, variableTypes[value.Name]

	case *ast.SelectorExpr:
		receiverName, receiverType := resolveReceiverType(
			value.X,
			variableTypes,
			structFieldTypes,
		)

		if receiverType == "" {
			return receiverName, ""
		}

		fields := structFieldTypes[receiverType]
		fieldType := fields[value.Sel.Name]

		return receiverName, fieldType

	case *ast.ParenExpr:
		return resolveReceiverType(
			value.X,
			variableTypes,
			structFieldTypes,
		)

	case *ast.StarExpr:
		return resolveReceiverType(
			value.X,
			variableTypes,
			structFieldTypes,
		)

	default:
		return "", ""
	}
}

func getExpressionType(expr ast.Expr) string {
	switch value := expr.(type) {

	case *ast.Ident:
		return value.Name

	case *ast.StarExpr:
		return getExpressionType(value.X)

	case *ast.SelectorExpr:
		prefix := getExpressionType(value.X)
		if prefix == "" {
			return ""
		}
		return prefix + "." + value.Sel.Name

	case *ast.IndexExpr:
		return getExpressionType(value.X)

	case *ast.IndexListExpr:
		return getExpressionType(value.X)

	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return getExpressionType(value.X)
		}

	case *ast.CompositeLit:
		return getExpressionType(value.Type)
	}

	return ""
}

func getReceiverName(expr ast.Expr) string {
	switch receiver := expr.(type) {
	case *ast.Ident:
		return receiver.Name

	case *ast.StarExpr:
		return getReceiverName(receiver.X)

	case *ast.IndexExpr:
		return getReceiverName(receiver.X)

	case *ast.IndexListExpr:
		return getReceiverName(receiver.X)
	}

	return ""
}

func formatNode(fset *token.FileSet, node ast.Node) string {
	var buffer bytes.Buffer

	if err := format.Node(&buffer, fset, node); err != nil {
		return ""
	}

	return buffer.String()
}
