package main

import (
	"context"
	"fmt"
	"log"

	"github.com/pratiksinha-rzp/context-graph/internal/database"
	"github.com/pratiksinha-rzp/context-graph/internal/services"
)

func main() {
	ctx := context.Background()

	db, err := database.Connect()
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer db.Close()

	const repositoryID = "d5cac1fb-ef35-4098-a928-889969bb69a1"
	const repositoryName = "pratiksinha-rzp/PaymentsIntegrationStudio"

	fmt.Println("Starting Go source parsing and persistence...")
	fmt.Println("Repository:", repositoryName)

	result, err := services.ParseAndPersistGoFiles(
		ctx,
		db,
		repositoryID,
		repositoryName,
	)
	if err != nil {
		log.Fatalf("Parsing failed: %v", err)
	}

	fmt.Println("\n========== PARSING SUMMARY ==========")
	fmt.Println("Total files:     ", result.TotalFiles)
	fmt.Println("Parsed files:    ", result.ParsedFiles)
	fmt.Println("Failed files:    ", result.FailedFiles)
	fmt.Println("Total symbols:   ", result.TotalSymbols)

	fmt.Println("\n========== SYMBOL BREAKDOWN ==========")
	fmt.Println("Functions:       ", result.TotalFunctions)
	fmt.Println("Methods:         ", result.TotalMethods)
	fmt.Println("Structs:         ", result.TotalStructs)
	fmt.Println("Interfaces:      ", result.TotalInterfaces)

	fmt.Println("\n========== CALL ANALYSIS ==========")
	fmt.Println("Total calls:             ", result.TotalCalls)
	fmt.Println("Resolved calls:          ", result.TotalResolvedCalls)

	fmt.Println("\n========== KNOWLEDGE GRAPH ==========")
	fmt.Println("Relationships created:   ", result.RelationshipsCreated)
	fmt.Println("Call sites persisted:    ", result.CallSitesPersisted)
	fmt.Println("Skipped relationship calls:", result.SkippedRelationshipCalls)
	fmt.Println("Relationship sync skipped:", result.RelationshipSyncSkipped)

	if result.RelationshipSyncSkipped {
		fmt.Println("\nWARNING: Relationship sync was skipped because one or more files failed to parse.")
	}
}
