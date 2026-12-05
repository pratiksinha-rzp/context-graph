package main

import (
	"fmt"
	"log"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
	"github.com/pratiksinha-rzp/context-graph/internal/services"
)

func main() {
	client, err := github.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	owner := "pratiksinha-rzp"
	repo := "PaymentsIntegrationStudio"

	tree, err := client.GetRepositoryTree(owner, repo, "main")
	if err != nil {
		log.Fatal(err)
	}

	var successCount int
	var failedCount int
	var totalBytes int64

	for _, item := range tree.Tree {
		if !services.IsEligibleFile(item) {
			continue
		}

		if item.Size > 1_000_000 {
			fmt.Println("SKIPPED (over 1 MB):", item.Path)
			continue
		}

		content, err := client.GetBlobContent(owner, repo, item.SHA)
		if err != nil {
			fmt.Printf("FAILED: %s - %v\n", item.Path, err)
			failedCount++
			continue
		}

		successCount++
		totalBytes += int64(len(content))

		fmt.Printf("FETCHED: %-65s %d bytes\n", item.Path, len(content))
	}

	fmt.Println("\n--- Fetch Summary ---")
	fmt.Println("Eligible files:", successCount+failedCount)
	fmt.Println("Successfully fetched:", successCount)
	fmt.Println("Failed:", failedCount)
	fmt.Println("Total content size:", totalBytes, "bytes")
}
