package parser

import "testing"

func TestResolveCalls(t *testing.T) {
	paymentSource := `package payment

import "fmt"

func ProcessPayment() {
	ValidatePayment()
	db.Save()
	make([]byte, 10)
	UnknownFunction()
	fmt.Println("Payment processed")
}
`

	validationSource := `package payment

func ValidatePayment() {
	println("Validating payment")
}
`

	paymentParsed, err := ParseGoFile("payment.go", paymentSource)
	if err != nil {
		t.Fatalf("failed to parse payment.go: %v", err)
	}

	validationParsed, err := ParseGoFile("validation.go", validationSource)
	if err != nil {
		t.Fatalf("failed to parse validation.go: %v", err)
	}

	files := []ParsedSourceFile{
		{
			FilePath: "payment/payment.go",
			Parsed:   paymentParsed,
		},
		{
			FilePath: "payment/validation.go",
			Parsed:   validationParsed,
		},
	}

	resolvedCalls := ResolveCalls(files)

	expected := map[string]string{
		"ValidatePayment": "internal_function",
		"Save":            "potential_method",
		"make":            "builtin",
		"UnknownFunction": "unresolved",
		"Println":         "external_package",
	}

	for calleeName, expectedType := range expected {
		found := false

		for _, call := range resolvedCalls {
			if call.CalleeName == calleeName {
				found = true

				if call.CallType != expectedType {
					t.Errorf(
						"%s: expected %s, got %s",
						calleeName,
						expectedType,
						call.CallType,
					)
				}

				if calleeName == "ValidatePayment" {
					if call.TargetFilePath != "payment/validation.go" {
						t.Errorf(
							"expected target file payment/validation.go, got %s",
							call.TargetFilePath,
						)
					}
				}

				break
			}
		}

		if !found {
			t.Errorf("expected call %s was not found", calleeName)
		}
	}
}
