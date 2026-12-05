package parser

import "testing"

func TestParseGoFileExtractsCalls(t *testing.T) {
	source := `package main

func ProcessPayment() {
    ValidatePayment()
    db.Save()
}

func ValidatePayment() {}
`

	parsed, err := ParseGoFile("payment.go", source)
	if err != nil {
		t.Fatalf("ParseGoFile returned error: %v", err)
	}

	if len(parsed.Calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(parsed.Calls), parsed.Calls)
	}

	expected := map[string]bool{
		"ValidatePayment": false,
		"Save":            false,
	}

	for _, call := range parsed.Calls {
		if _, exists := expected[call.CalleeName]; !exists {
			t.Errorf("unexpected callee: %s", call.CalleeName)
			continue
		}

		expected[call.CalleeName] = true
	}

	for name, found := range expected {
		if !found {
			t.Errorf("expected call to %s was not extracted", name)
		}
	}
}
