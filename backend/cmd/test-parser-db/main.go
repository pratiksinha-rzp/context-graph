package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/pratiksinha-rzp/context-graph/internal/database"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

const repositoryID = "d5cac1fb-ef35-4098-a928-889969bb69a1"

func main() {
	db, err := database.Connect()
	if err != nil {
		log.Fatal("Database connection failed:", err)
	}
	defer db.Close()

	rows, err := db.Query(context.Background(), `
		SELECT external_id, body
		FROM documents
		WHERE repository_id = $1
		  AND source_type = 'file'
		  AND title LIKE '%.go'
		ORDER BY title
	`, repositoryID)
	if err != nil {
		log.Fatal("Failed to fetch documents:", err)
	}
	defer rows.Close()

	totalFiles := 0
	successfulFiles := 0
	failedFiles := 0
	totalImports := 0
	totalSymbols := 0

	symbolCounts := make(map[string]int)

	for rows.Next() {
		var externalID string
		var source string

		if err := rows.Scan(&externalID, &source); err != nil {
			log.Printf("Failed to scan document: %v", err)
			failedFiles++
			continue
		}

		totalFiles++

		result, err := parser.ParseGoFile(externalID, source)
		if err != nil {
			log.Printf("Parse failed: %s: %v", externalID, err)
			failedFiles++
			continue
		}

		successfulFiles++
		totalImports += len(result.Imports)
		totalSymbols += len(result.Symbols)

		for _, symbol := range result.Symbols {
			symbolCounts[symbol.Kind]++
		}

		filePath := externalID
		if parts := strings.SplitN(externalID, ":", 2); len(parts) == 2 {
			filePath = parts[1]
		}

		fmt.Printf(
			"Parsed: %-55s Imports: %-3d Symbols: %d\n",
			filePath,
			len(result.Imports),
			len(result.Symbols),
		)
	}

	if err := rows.Err(); err != nil {
		log.Fatal("Document iteration failed:", err)
	}

	fmt.Println("\n========== PARSING SUMMARY ==========")
	fmt.Println("Total Go files:", totalFiles)
	fmt.Println("Successfully parsed:", successfulFiles)
	fmt.Println("Failed:", failedFiles)
	fmt.Println("Total imports:", totalImports)
	fmt.Println("Total symbols:", totalSymbols)

	fmt.Println("\n========== SYMBOL BREAKDOWN ==========")
	for _, kind := range []string{"function", "method", "struct", "interface"} {
		fmt.Printf("%-12s %d\n", kind, symbolCounts[kind])
	}
}
