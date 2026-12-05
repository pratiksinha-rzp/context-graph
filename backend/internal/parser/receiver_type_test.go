package parser

import "testing"

func TestParseGoFileExtractsReceiverType(t *testing.T) {
	source := `package payment

type Database struct{}

func (db *Database) Save() {}

func ProcessPayment(db *Database) {
	db.Save()
}
`

	parsed, err := ParseGoFile("payment.go", source)
	if err != nil {
		t.Fatalf("failed to parse Go file: %v", err)
	}

	found := false

	for _, call := range parsed.Calls {
		if call.CalleeName == "Save" {
			found = true

			if call.Receiver != "db" {
				t.Errorf("expected receiver db, got %s", call.Receiver)
			}

			if call.ReceiverType != "Database" {
				t.Errorf("expected receiver type Database, got %s", call.ReceiverType)
			}
		}
	}

	if !found {
		t.Fatal("expected Save call was not found")
	}
}

func TestResolveCallsFindsInternalMethod(t *testing.T) {
	source := `package payment

type Database struct{}

func (db *Database) Save() {}

func ProcessPayment(db *Database) {
	db.Save()
}
`

	parsed, err := ParseGoFile("payment.go", source)
	if err != nil {
		t.Fatalf("failed to parse Go file: %v", err)
	}

	files := []ParsedSourceFile{
		{
			FilePath: "payment/payment.go",
			Parsed:   parsed,
		},
	}

	resolved := ResolveCalls(files)

	for _, call := range resolved {
		if call.CalleeName == "Save" {
			if call.CallType != CallTypeInternalMethod {
				t.Errorf("expected internal_method, got %s", call.CallType)
			}

			if call.TargetFilePath != "payment/payment.go" {
				t.Errorf("unexpected target file: %s", call.TargetFilePath)
			}

			return
		}
	}

	t.Fatal("Save call was not resolved")
}

func TestParseGoFileExtractsConstructorReceiverType(t *testing.T) {
	source := `package payment

type Database struct{}

func (db *Database) Save() {}

func NewDatabase() *Database {
	return &Database{}
}

func ProcessPayment() {
	db := NewDatabase()
	db.Save()
}
`

	parsed, err := ParseGoFile("payment.go", source)
	if err != nil {
		t.Fatalf("failed to parse Go file: %v", err)
	}

	found := false

	for _, call := range parsed.Calls {
		if call.CalleeName == "Save" {
			found = true

			if call.ReceiverType != "Database" {
				t.Errorf("expected Database, got %s", call.ReceiverType)
			}
		}
	}

	if !found {
		t.Fatal("Save call was not found")
	}
}

func TestResolveCallsFindsCrossFileInternalMethod(t *testing.T) {
	paymentSource := `package payment

func ProcessPayment(db *Database) {
	db.Save()
}
`

	databaseSource := `package payment

type Database struct{}

func (db *Database) Save() {}
`

	paymentParsed, err := ParseGoFile("payment.go", paymentSource)
	if err != nil {
		t.Fatalf("failed to parse payment.go: %v", err)
	}

	databaseParsed, err := ParseGoFile("database.go", databaseSource)
	if err != nil {
		t.Fatalf("failed to parse database.go: %v", err)
	}

	files := []ParsedSourceFile{
		{
			FilePath: "payment/payment.go",
			Parsed:   paymentParsed,
		},
		{
			FilePath: "payment/database.go",
			Parsed:   databaseParsed,
		},
	}

	resolved := ResolveCalls(files)

	for _, call := range resolved {
		if call.CalleeName == "Save" {
			if call.CallType != CallTypeInternalMethod {
				t.Errorf("expected internal_method, got %s", call.CallType)
			}

			if call.TargetFilePath != "payment/database.go" {
				t.Errorf(
					"expected target file payment/database.go, got %s",
					call.TargetFilePath,
				)
			}

			return
		}
	}

	t.Fatal("Save call was not resolved")
}

func TestParseGoFilesExtractsCrossFileConstructorReceiverType(t *testing.T) {
	databaseSource := `package payment

type Database struct{}

func (db *Database) Save() {}

func NewDatabase() *Database {
	return &Database{}
}
`

	paymentSource := `package payment

func ProcessPayment() {
	db := NewDatabase()
	db.Save()
}
`

	files := []SourceFile{
		{
			FilePath: "payment/database.go",
			Source:   databaseSource,
		},
		{
			FilePath: "payment/payment.go",
			Source:   paymentSource,
		},
	}

	parsedFiles, parseErrors := ParseGoFiles(files)

	if len(parseErrors) > 0 {
		for _, parseErr := range parseErrors {
			t.Errorf("failed to parse %s: %v", parseErr.FilePath, parseErr.Err)
		}
		t.FailNow()
	}

	if len(parsedFiles) != 2 {
		t.Fatalf("expected 2 parsed files, got %d", len(parsedFiles))
	}

	resolved := ResolveCalls(parsedFiles)

	for _, call := range resolved {
		if call.CalleeName == "Save" {
			if call.ReceiverType != "Database" {
				t.Errorf("expected receiver type Database, got %s", call.ReceiverType)
			}

			if call.CallType != CallTypeInternalMethod {
				t.Errorf("expected internal_method, got %s", call.CallType)
			}

			if call.TargetFilePath != "payment/database.go" {
				t.Errorf(
					"expected target file payment/database.go, got %s",
					call.TargetFilePath,
				)
			}

			return
		}
	}

	t.Fatal("Save call was not resolved")
}

func TestParseGoFilesResolvesNestedStructFieldReceivers(t *testing.T) {
	source := `package payment

type Repository struct{}

func (r *Repository) Create() {}

type Service struct {
	repo *Repository
}

func (s *Service) Create() {
	s.repo.Create()
}

type Handler struct {
	service *Service
}

func (h *Handler) Create() {
	h.service.Create()
}
`

	files := []SourceFile{
		{
			FilePath: "payment/payment.go",
			Source:   source,
		},
	}

	parsedFiles, parseErrors := ParseGoFiles(files)

	if len(parseErrors) > 0 {
		for _, parseErr := range parseErrors {
			t.Errorf("failed to parse %s: %v", parseErr.FilePath, parseErr.Err)
		}
		t.FailNow()
	}

	if len(parsedFiles) != 1 {
		t.Fatalf("expected 1 parsed file, got %d", len(parsedFiles))
	}

	resolved := ResolveCalls(parsedFiles)

	expectedCalls := map[string]string{
		"Handler:Create": "Service",
		"Service:Create": "Repository",
	}

	for key, expectedReceiverType := range expectedCalls {
		found := false

		for _, call := range resolved {
			actualKey := call.CallerReceiver + ":" + call.CallerName

			if actualKey != key || call.CalleeName != "Create" {
				continue
			}

			found = true

			if call.ReceiverType != expectedReceiverType {
				t.Errorf(
					"%s: expected receiver type %s, got %s",
					key,
					expectedReceiverType,
					call.ReceiverType,
				)
			}

			if call.CallType != CallTypeInternalMethod {
				t.Errorf(
					"%s: expected internal_method, got %s",
					key,
					call.CallType,
				)
			}
		}

		if !found {
			t.Errorf("expected nested Create call from %s was not resolved", key)
		}
	}
}
