package main

import (
	"fmt"
	"log"
	"os"

	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("Usage: go run ./cmd/test-parser <go-file-path>")
	}

	filePath := os.Args[1]

	source, err := os.ReadFile(filePath)
	if err != nil {
		log.Fatalf("Failed to read file: %v", err)
	}

	result, err := parser.ParseGoFile(filePath, string(source))
	if err != nil {
		log.Fatalf("Failed to parse file: %v", err)
	}

	fmt.Println("\n========== PARSED FILE ==========")
	fmt.Println("File:", filePath)
	fmt.Println("Package:", result.PackageName)

	fmt.Println("\n========== IMPORTS ==========")
	for _, imp := range result.Imports {
		fmt.Printf("Alias: %-15s Path: %s\n", imp.Alias, imp.Path)
	}

	fmt.Println("\n========== SYMBOLS ==========")
	for _, symbol := range result.Symbols {
		fmt.Printf(
			"Kind: %-10s Name: %-30s Receiver: %-20s Lines: %d-%d\n",
			symbol.Kind,
			symbol.Name,
			symbol.Receiver,
			symbol.StartLine,
			symbol.EndLine,
		)
	}

	fmt.Printf("\nTotal imports: %d\n", len(result.Imports))
	fmt.Printf("Total symbols: %d\n", len(result.Symbols))
}
