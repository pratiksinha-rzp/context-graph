package main

import (
	"fmt"
	"log"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
)

func main() {
	client, err := github.NewClient()
	if err != nil {
		log.Fatal("GitHub client initialization failed: ", err)
	}

	contents, err := client.GetRepositoryContents(
		"pratiksinha-rzp",
		"ResolveAI",
		"",
	)
	if err != nil {
		log.Fatal("Failed to fetch repository contents: ", err)
	}

	fmt.Printf("Found %d items in ResolveAI:\n\n", len(contents))

	for _, item := range contents {
		fmt.Printf("Name: %s\n", item.Name)
		fmt.Printf("Path: %s\n", item.Path)
		fmt.Printf("Type: %s\n", item.Type)
		fmt.Printf("URL: %s\n", item.HTMLURL)
		fmt.Println("-------------------------")
	}
}
