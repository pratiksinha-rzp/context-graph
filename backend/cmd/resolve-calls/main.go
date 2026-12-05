package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/database"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

const repositoryID = "d5cac1fb-ef35-4098-a928-889969bb69a1"

type goDocument struct {
	ID         string
	Title      string
	Body       string
	ExternalID string
}

func main() {
	ctx := context.Background()

	db, err := database.Connect()
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer db.Close()

	documents, err := loadGoDocuments(ctx, db)
	if err != nil {
		log.Fatalf("Failed to load Go documents: %v", err)
	}

	fmt.Printf("Go files loaded: %d\n", len(documents))

	files := make([]parser.ParsedSourceFile, 0, len(documents))

	for _, doc := range documents {
		filePath := doc.Title

		parts := strings.SplitN(doc.ExternalID, ":", 2)
		if len(parts) == 2 && parts[1] != "" {
			filePath = parts[1]
		}

		parsed, err := parser.ParseGoFile(filePath, doc.Body)
		if err != nil {
			fmt.Printf("Failed to parse %s: %v\n", filePath, err)
			continue
		}

		files = append(files, parser.ParsedSourceFile{
			FilePath: filePath,
			Parsed:   parsed,
		})
	}

	fmt.Printf("Successfully parsed: %d\n", len(files))

	resolvedCalls := parser.ResolveCalls(files)

	counts := map[string]int{}

	for _, call := range resolvedCalls {
		counts[call.CallType]++
	}

	callTypes := []struct {
		key   string
		label string
	}{
		{parser.CallTypeInternalFunction, "Internal function calls"},
		{parser.CallTypeInternalMethod, "Internal method calls"},
		{parser.CallTypeExternalPackage, "External package calls"},
		{parser.CallTypePotentialMethod, "Potential method calls"},
		{parser.CallTypeBuiltin, "Built-in calls"},
		{parser.CallTypeUnresolved, "Unresolved calls"},
	}

	fmt.Println("\n========== CALL RESOLUTION REPORT ==========")
	fmt.Printf("%-30s %d\n", "Total calls:", len(resolvedCalls))

	classifiedTotal := 0

	for _, callType := range callTypes {
		count := counts[callType.key]
		classifiedTotal += count
		fmt.Printf("%-30s %d\n", callType.label+":", count)
	}

	unclassified := len(resolvedCalls) - classifiedTotal

	fmt.Println("--------------------------------------------")
	fmt.Printf("%-30s %d\n", "Classified calls:", classifiedTotal)
	fmt.Printf("%-30s %d\n", "Unclassified calls:", unclassified)
	fmt.Println("============================================")

	fmt.Println("\nSample resolved calls:")

	limit := 15
	if len(resolvedCalls) < limit {
		limit = len(resolvedCalls)
	}

	for i := 0; i < limit; i++ {
		call := resolvedCalls[i]

		fmt.Printf(
			"%s:%d | %s -> %s | %s\n",
			call.SourceFilePath,
			call.StartLine,
			call.CallerName,
			call.CalleeName,
			call.CallType,
		)

		if call.TargetFilePath != "" {
			fmt.Printf("  Target: %s\n", call.TargetFilePath)
		}
	}

	fmt.Println("\nCall resolution completed.")
}

func loadGoDocuments(
	ctx context.Context,
	db *pgxpool.Pool,
) ([]goDocument, error) {
	query := `
		SELECT id, title, body, external_id
		FROM documents
		WHERE repository_id = $1
		  AND source_type = 'file'
		  AND title LIKE '%.go'
		ORDER BY title ASC
	`

	rows, err := db.Query(ctx, query, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("failed to query documents: %w", err)
	}
	defer rows.Close()

	var documents []goDocument

	for rows.Next() {
		var doc goDocument

		if err := rows.Scan(
			&doc.ID,
			&doc.Title,
			&doc.Body,
			&doc.ExternalID,
		); err != nil {
			return nil, fmt.Errorf("failed to scan documents: %w", err)
		}

		documents = append(documents, doc)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating documents: %w", err)
	}

	return documents, nil
}
