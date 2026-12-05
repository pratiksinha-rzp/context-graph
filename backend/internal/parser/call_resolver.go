package parser

import (
	"path"
	"strings"
)

const (
	CallTypeInternalFunction = "internal_function"
	CallTypeInternalMethod   = "internal_method"
	CallTypeExternalPackage  = "external_package"
	CallTypePotentialMethod  = "potential_method"
	CallTypeBuiltin          = "builtin"
	CallTypeUnresolved       = "unresolved"
)

type ParsedSourceFile struct {
	FilePath string
	Parsed   *ParsedFile
}

type ResolvedCall struct {
	CallerName     string `json:"caller_name"`
	CallerReceiver string `json:"caller_receiver,omitempty"`

	CalleeName         string `json:"callee_name"`
	Receiver           string `json:"receiver,omitempty"`
	ReceiverType       string `json:"receiver_type,omitempty"`
	ExternalImportPath string `json:"external_import_path,omitempty"`

	CallType       string `json:"call_type"`
	SourceFilePath string `json:"source_file_path"`
	TargetFilePath string `json:"target_file_path,omitempty"`

	StartLine   int `json:"start_line"`
	StartOffset int `json:"start_offset"`
	EndOffset   int `json:"end_offset"`
}

var builtinFunctions = map[string]bool{
	"append": true, "cap": true, "clear": true,
	"close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true,
	"make": true, "max": true, "min": true,
	"new": true, "panic": true, "print": true,
	"println": true, "real": true, "recover": true,
}

type packageImport struct {
	Alias      string
	ImportPath string
}

func ResolveCalls(files []ParsedSourceFile) []ResolvedCall {
	return resolveCalls(files, "", "")
}

// ResolveCallsWithModule resolves calls across packages belonging
// to the same Go module.
//
// moduleDir is the directory containing go.mod, relative to the
// repository root. For example: "backend".
func ResolveCallsWithModule(
	files []ParsedSourceFile,
	modulePath string,
	moduleDir string,
) []ResolvedCall {
	return resolveCalls(files, modulePath, moduleDir)
}

func resolveCalls(
	files []ParsedSourceFile,
	modulePath string,
	moduleDir string,
) []ResolvedCall {
	functionIndex := make(map[string][]string)
	methodIndex := make(map[string][]string)
	localPackages := make(map[string]string)

	// First pass: index all local packages and their symbols.
	for _, file := range files {
		if file.Parsed == nil {
			continue
		}

		packageKey := getPackageKey(file)

		importPath := getModuleImportPath(
			file.FilePath,
			modulePath,
			moduleDir,
		)

		if importPath != "" {
			localPackages[importPath] = packageKey
		}

		for _, symbol := range file.Parsed.Symbols {
			switch symbol.Kind {
			case "function":
				key := packageKey + ":" + symbol.Name
				functionIndex[key] = append(
					functionIndex[key],
					file.FilePath,
				)

			case "method":
				if symbol.Receiver == "" {
					continue
				}

				key := packageKey + ":" +
					symbol.Receiver + ":" + symbol.Name

				methodIndex[key] = append(
					methodIndex[key],
					file.FilePath,
				)
			}
		}
	}

	var resolvedCalls []ResolvedCall

	// Second pass: resolve calls.
	for _, file := range files {
		if file.Parsed == nil {
			continue
		}

		packageKey := getPackageKey(file)
		imports := getImportedPackages(file)

		for _, call := range file.Parsed.Calls {
			resolved := ResolvedCall{
				CallerName:     call.CallerName,
				CallerReceiver: call.CallerReceiver,
				CalleeName:     call.CalleeName,
				Receiver:       call.Receiver,
				ReceiverType:   call.ReceiverType,
				SourceFilePath: file.FilePath,
				StartLine:      call.StartLine,
				StartOffset:    call.StartOffset,
				EndOffset:      call.EndOffset,
			}

			switch {
			case call.Receiver != "":
				imp, isImported := imports[call.Receiver]

				if isImported {
					targetPackageKey, isLocal := localPackages[imp.ImportPath]

					if isLocal {
						// Example: service.NewService()
						key := targetPackageKey + ":" + call.CalleeName
						targetFiles := functionIndex[key]

						if len(targetFiles) == 1 {
							resolved.CallType = CallTypeInternalFunction
							resolved.TargetFilePath = targetFiles[0]
						} else {
							resolved.CallType = CallTypeUnresolved
						}
					} else {
						// External package function.
						// Example: http.Get()
						resolved.CallType = CallTypeExternalPackage
						resolved.ExternalImportPath = imp.ImportPath
					}

				} else if call.ReceiverType != "" {
					targetPackageKey := packageKey
					typeName := call.ReceiverType

					// Example: service.Service
					if strings.Contains(typeName, ".") {
						parts := strings.SplitN(typeName, ".", 2)

						typeImport, exists := imports[parts[0]]
						if exists {
							if localKey, local := localPackages[typeImport.ImportPath]; local {
								targetPackageKey = localKey
								typeName = parts[1]
							} else {
								// External type method.
								// Example: pgxpool.Pool.Exec()
								resolved.CallType = CallTypeExternalPackage
								resolved.ExternalImportPath = typeImport.ImportPath
								resolvedCalls = append(resolvedCalls, resolved)
								continue
							}
						}
					}

					key := targetPackageKey + ":" +
						typeName + ":" + call.CalleeName

					targetFiles := methodIndex[key]

					if len(targetFiles) == 1 {
						resolved.CallType = CallTypeInternalMethod
						resolved.TargetFilePath = targetFiles[0]
					} else {
						resolved.CallType = CallTypePotentialMethod
					}
				} else {
					resolved.CallType = CallTypePotentialMethod
				}

			case builtinFunctions[call.CalleeName]:
				resolved.CallType = CallTypeBuiltin

			default:
				key := packageKey + ":" + call.CalleeName
				targetFiles := functionIndex[key]

				switch len(targetFiles) {
				case 0:
					resolved.CallType = CallTypeUnresolved
				case 1:
					resolved.CallType = CallTypeInternalFunction
					resolved.TargetFilePath = targetFiles[0]
				default:
					resolved.CallType = CallTypeUnresolved
				}
			}

			resolvedCalls = append(resolvedCalls, resolved)
		}
	}

	return resolvedCalls
}

func getImportedPackages(file ParsedSourceFile) map[string]packageImport {
	imports := make(map[string]packageImport)

	if file.Parsed == nil {
		return imports
	}

	for _, imp := range file.Parsed.Imports {
		alias := imp.Alias

		if alias == "" {
			alias = path.Base(imp.Path)
		}

		if alias == "_" || alias == "." || alias == "" {
			continue
		}

		imports[alias] = packageImport{
			Alias:      alias,
			ImportPath: imp.Path,
		}
	}

	return imports
}

func getModuleImportPath(
	filePath string,
	modulePath string,
	moduleDir string,
) string {
	if modulePath == "" {
		return ""
	}

	moduleDir = strings.Trim(moduleDir, "/")
	filePath = path.Clean(filePath)

	if moduleDir != "" {
		prefix := moduleDir + "/"

		if !strings.HasPrefix(filePath, prefix) {
			return ""
		}

		filePath = strings.TrimPrefix(filePath, prefix)
	}

	dir := path.Dir(filePath)

	if dir == "." {
		return modulePath
	}

	return modulePath + "/" + dir
}

func getPackageKey(file ParsedSourceFile) string {
	if file.Parsed == nil {
		return ""
	}

	return path.Dir(file.FilePath) + ":" + file.Parsed.PackageName
}
