package services

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

type GoParsingResult struct {
	TotalFiles               int
	ParsedFiles              int
	FailedFiles              int
	TotalSymbols             int
	TotalFunctions           int
	TotalMethods             int
	TotalStructs             int
	TotalInterfaces          int
	TotalCalls               int
	TotalResolvedCalls       int
	RelationshipsCreated     int
	CallSitesPersisted       int
	SkippedRelationshipCalls int
	RelationshipSyncSkipped  bool
}

type goDocument struct {
	ID         string
	Title      string
	Body       string
	ExternalID string
}

func ParseAndPersistGoFiles(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	repositoryName string,
) (*GoParsingResult, error) {

	result := &GoParsingResult{}

	rows, err := db.Query(ctx, `
		SELECT id, title, body, external_id
		FROM documents
		WHERE repository_id = $1
		  AND source_provider = 'github'
		  AND source_type = 'file'
		  AND LOWER(title) LIKE '%.go'
		ORDER BY title
	`, repositoryID)

	if err != nil {
		return nil, fmt.Errorf("failed to fetch Go documents: %w", err)
	}

	var documents []goDocument

	for rows.Next() {
		var doc goDocument

		if err := rows.Scan(
			&doc.ID,
			&doc.Title,
			&doc.Body,
			&doc.ExternalID,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to scan Go document: %w", err)
		}

		documents = append(documents, doc)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("failed while reading Go documents: %w", err)
	}

	rows.Close()

	result.TotalFiles = len(documents)

	// Build source files and maintain a mapping to their database documents.
	sourceFiles := make([]parser.SourceFile, 0, len(documents))
	documentsByPath := make(map[string]goDocument)

	for _, doc := range documents {
		filePath := doc.Title

		parts := strings.SplitN(doc.ExternalID, ":", 2)
		if len(parts) == 2 && parts[1] != "" {
			filePath = parts[1]
		}

		sourceFiles = append(sourceFiles, parser.SourceFile{
			FilePath: filePath,
			Source:   doc.Body,
		})

		documentsByPath[filePath] = doc
	}

	// Parse all files together so sibling files can share
	// package-level constructor return type information.
	parsedSourceFiles, parseErrors := parser.ParseGoFiles(sourceFiles)

	result.FailedFiles = len(parseErrors)

	for _, parseErr := range parseErrors {
		fmt.Printf(
			"Failed to parse %s: %v\n",
			parseErr.FilePath,
			parseErr.Err,
		)
	}

	// Persist each successfully parsed file.
	var persistedSourceFiles []parser.ParsedSourceFile

	for _, parsedSource := range parsedSourceFiles {
		doc, exists := documentsByPath[parsedSource.FilePath]
		if !exists {
			result.FailedFiles++
			fmt.Printf(
				"Failed to find database document for %s\n",
				parsedSource.FilePath,
			)
			continue
		}

		parsed := parsedSource.Parsed

		err := repositories.PersistParsedGoFile(
			ctx,
			db,
			doc.ID,
			doc.Body,
			parsedSource.FilePath,
			repositoryName,
			parsed,
		)

		if err != nil {
			result.FailedFiles++
			fmt.Printf(
				"Failed to persist %s: %v\n",
				parsedSource.FilePath,
				err,
			)
			continue
		}

		persistedSourceFiles = append(
			persistedSourceFiles,
			parsedSource,
		)

		result.ParsedFiles++
		result.TotalSymbols += len(parsed.Symbols)
		result.TotalCalls += len(parsed.Calls)

		for _, symbol := range parsed.Symbols {
			switch strings.ToLower(symbol.Kind) {
			case "function":
				result.TotalFunctions++
			case "method":
				result.TotalMethods++
			case "struct":
				result.TotalStructs++
			case "interface":
				result.TotalInterfaces++
			}
		}

		fmt.Printf(
			"Processed: %-55s Symbols: %-3d Calls: %d\n",
			parsedSource.FilePath,
			len(parsed.Symbols),
			len(parsed.Calls),
		)
	}

	// Never replace the existing call graph using incomplete results.
	if result.FailedFiles > 0 {
		result.RelationshipSyncSkipped = true

		fmt.Printf(
			"\nWARNING: Skipping relationship sync because %d file(s) failed.\n",
			result.FailedFiles,
		)

		return result, nil
	}

	// Resolve calls after every file has been parsed and persisted.
	resolvedCalls := parser.ResolveCallsWithModule(
		persistedSourceFiles,
		"payments-integration-studio",
		"backend",
	)
	result.TotalResolvedCalls = len(resolvedCalls)

	fmt.Println("\nCall resolution completed.")
	fmt.Println("Resolved call records:", result.TotalResolvedCalls)

	// Persist confidently resolved internal relationships.
	relationshipResult, err := repositories.PersistCallRelationships(
		ctx,
		db,
		repositoryName,
		resolvedCalls,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to persist call relationships: %w", err)
	}

	result.RelationshipsCreated = relationshipResult.RelationshipsCreated
	result.CallSitesPersisted = relationshipResult.CallSitesPersisted
	result.SkippedRelationshipCalls = relationshipResult.SkippedCalls

	return result, nil
}
