package parser

import "testing"

func TestResolveCallsWithModuleResolvesImportedFunction(t *testing.T) {
	files := []ParsedSourceFile{
		{
			FilePath: "backend/internal/service/service.go",
			Parsed: &ParsedFile{
				PackageName: "service",
				Symbols: []ParsedSymbol{
					{Name: "NewService", Kind: "function"},
				},
			},
		},
		{
			FilePath: "backend/internal/handler/handler.go",
			Parsed: &ParsedFile{
				PackageName: "handler",
				Imports: []ParsedImport{
					{
						Path: "payments-integration-studio/internal/service",
					},
				},
				Calls: []ParsedCall{
					{
						CallerName: "Create",
						Receiver:   "service",
						CalleeName: "NewService",
					},
				},
			},
		},
	}

	resolved := ResolveCallsWithModule(
		files,
		"payments-integration-studio",
		"backend",
	)

	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved call, got %d", len(resolved))
	}

	call := resolved[0]

	if call.CallType != CallTypeInternalFunction {
		t.Errorf("expected internal_function, got %s", call.CallType)
	}

	if call.TargetFilePath != "backend/internal/service/service.go" {
		t.Errorf("unexpected target file: %s", call.TargetFilePath)
	}
}

func TestResolveCallsWithModuleResolvesImportedMethod(t *testing.T) {
	files := []ParsedSourceFile{
		{
			FilePath: "backend/internal/service/service.go",
			Parsed: &ParsedFile{
				PackageName: "service",
				Symbols: []ParsedSymbol{
					{
						Name:     "Create",
						Kind:     "method",
						Receiver: "Service",
					},
				},
			},
		},
		{
			FilePath: "backend/internal/handler/handler.go",
			Parsed: &ParsedFile{
				PackageName: "handler",
				Imports: []ParsedImport{
					{
						Path: "payments-integration-studio/internal/service",
					},
				},
				Calls: []ParsedCall{
					{
						CallerName:   "Create",
						Receiver:     "h",
						ReceiverType: "service.Service",
						CalleeName:   "Create",
					},
				},
			},
		},
	}

	resolved := ResolveCallsWithModule(
		files,
		"payments-integration-studio",
		"backend",
	)

	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved call, got %d", len(resolved))
	}

	call := resolved[0]

	if call.CallType != CallTypeInternalMethod {
		t.Errorf("expected internal_method, got %s", call.CallType)
	}

	if call.TargetFilePath != "backend/internal/service/service.go" {
		t.Errorf("unexpected target file: %s", call.TargetFilePath)
	}
}

func TestResolveCallsWithModuleKeepsExternalPackagesExternal(t *testing.T) {
	files := []ParsedSourceFile{
		{
			FilePath: "backend/internal/handler/handler.go",
			Parsed: &ParsedFile{
				PackageName: "handler",
				Imports: []ParsedImport{
					{Path: "fmt"},
				},
				Calls: []ParsedCall{
					{
						CallerName: "Create",
						Receiver:   "fmt",
						CalleeName: "Println",
					},
				},
			},
		},
	}

	resolved := ResolveCallsWithModule(
		files,
		"payments-integration-studio",
		"backend",
	)

	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved call, got %d", len(resolved))
	}

	if resolved[0].CallType != CallTypeExternalPackage {
		t.Errorf(
			"expected external_package, got %s",
			resolved[0].CallType,
		)
	}

	if resolved[0].ExternalImportPath != "fmt" {
		t.Errorf(
			"expected external import path fmt, got %s",
			resolved[0].ExternalImportPath,
		)
	}
}

func TestResolveCallsWithModuleSupportsImportAlias(t *testing.T) {
	files := []ParsedSourceFile{
		{
			FilePath: "backend/internal/service/service.go",
			Parsed: &ParsedFile{
				PackageName: "service",
				Symbols: []ParsedSymbol{
					{Name: "NewService", Kind: "function"},
				},
			},
		},
		{
			FilePath: "backend/internal/handler/handler.go",
			Parsed: &ParsedFile{
				PackageName: "handler",
				Imports: []ParsedImport{
					{
						Alias: "svc",
						Path:  "payments-integration-studio/internal/service",
					},
				},
				Calls: []ParsedCall{
					{
						CallerName: "Create",
						Receiver:   "svc",
						CalleeName: "NewService",
					},
				},
			},
		},
	}

	resolved := ResolveCallsWithModule(
		files,
		"payments-integration-studio",
		"backend",
	)

	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved call, got %d", len(resolved))
	}

	if resolved[0].CallType != CallTypeInternalFunction {
		t.Errorf(
			"expected internal_function, got %s",
			resolved[0].CallType,
		)
	}
}

func TestParseGoFilesResolvesCrossPackageStructFieldMethod(t *testing.T) {
	serviceSource := `package service

type Service struct{}

func (s *Service) Create() {}
`

	handlerSource := `package handler

import "payments-integration-studio/internal/service"

type Handler struct {
	service *service.Service
}

func (h *Handler) Create() {
	h.service.Create()
}
`

	parsedFiles, parseErrors := ParseGoFiles([]SourceFile{
		{
			FilePath: "backend/internal/service/service.go",
			Source:   serviceSource,
		},
		{
			FilePath: "backend/internal/handler/handler.go",
			Source:   handlerSource,
		},
	})

	if len(parseErrors) > 0 {
		for _, parseErr := range parseErrors {
			t.Errorf("parse error: %v", parseErr)
		}
		t.FailNow()
	}

	var found bool

	for _, file := range parsedFiles {
		if file.FilePath != "backend/internal/handler/handler.go" {
			continue
		}

		for _, call := range file.Parsed.Calls {
			if call.CalleeName != "Create" || call.Receiver != "h" {
				continue
			}

			found = true

			if call.ReceiverType != "service.Service" {
				t.Errorf(
					"expected receiver type service.Service, got %s",
					call.ReceiverType,
				)
			}
		}
	}

	if !found {
		t.Fatal("cross-package Create call was not extracted")
	}

	resolved := ResolveCallsWithModule(
		parsedFiles,
		"payments-integration-studio",
		"backend",
	)

	for _, call := range resolved {
		if call.CalleeName != "Create" || call.Receiver != "h" {
			continue
		}

		if call.CallType != CallTypeInternalMethod {
			t.Errorf(
				"expected internal_method, got %s",
				call.CallType,
			)
		}

		if call.TargetFilePath != "backend/internal/service/service.go" {
			t.Errorf(
				"unexpected target file: %s",
				call.TargetFilePath,
			)
		}

		return
	}

	t.Fatal("cross-package method was not resolved")
}

func TestResolveCallsWithModuleResolvesExternalStructFieldMethod(t *testing.T) {
	source := `package scenario

import "github.com/jackc/pgx/v5/pgxpool"

type Repository struct {
	DB *pgxpool.Pool
}

func (r *Repository) Create() error {
	_, err := r.DB.Exec()
	return err
}
`

	files, parseErrors := ParseGoFiles([]SourceFile{
		{
			FilePath: "backend/internal/scenario/repository.go",
			Source:   source,
		},
	})

	if len(parseErrors) > 0 {
		t.Fatalf("parsing failed: %v", parseErrors)
	}

	var execCall *ParsedCall

	for i := range files[0].Parsed.Calls {
		if files[0].Parsed.Calls[i].CalleeName == "Exec" {
			execCall = &files[0].Parsed.Calls[i]
			break
		}
	}

	if execCall == nil {
		t.Fatal("expected Exec call to be extracted")
	}

	if execCall.Receiver != "r" {
		t.Errorf("expected receiver r, got %q", execCall.Receiver)
	}

	if execCall.ReceiverType != "pgxpool.Pool" {
		t.Errorf(
			"expected receiver type pgxpool.Pool, got %q",
			execCall.ReceiverType,
		)
	}

	resolved := ResolveCallsWithModule(
		files,
		"payments-integration-studio",
		"backend",
	)

	var resolvedExec *ResolvedCall

	for i := range resolved {
		if resolved[i].CalleeName == "Exec" {
			resolvedExec = &resolved[i]
			break
		}
	}

	if resolvedExec == nil {
		t.Fatal("expected Exec call to be resolved")
	}

	if resolvedExec.CallType != CallTypeExternalPackage {
		t.Errorf(
			"expected external_package, got %s",
			resolvedExec.CallType,
		)
	}

	if resolvedExec.ExternalImportPath != "github.com/jackc/pgx/v5/pgxpool" {
		t.Errorf(
			"expected external import path github.com/jackc/pgx/v5/pgxpool, got %s",
			resolvedExec.ExternalImportPath,
		)
	}
}
