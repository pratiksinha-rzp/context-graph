package main

import (
	"fmt"
	"log"
	"os"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
	"github.com/pratiksinha-rzp/context-graph/internal/services"
)

func main() {
	client, err := github.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	branch := "main"

	tree, err := client.GetRepositoryTree(
		"pratiksinha-rzp",
		"PaymentsIntegrationStudio",
		branch,
	)
	if err != nil {
		log.Fatal(err)
	}

	var eligible int

	for _, item := range tree.Tree {
		if services.IsEligibleFile(item) {
			fmt.Println(item.Path)
			eligible++
		}
	}

	fmt.Println("\n--- Summary ---")
	fmt.Println("Total tree items:", len(tree.Tree))
	fmt.Println("Eligible files:", eligible)
	fmt.Println("Excluded items:", len(tree.Tree)-eligible)

	_ = os.Stdout
}
