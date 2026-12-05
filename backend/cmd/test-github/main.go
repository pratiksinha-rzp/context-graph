
package main

import (
	"fmt"
	"log"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
)

func main() {
	client, err := github.NewClient()
	if err != nil {
		log.Fatal(err)
	}

	repos, err := client.GetRepositories()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Found %d repositories:\n\n", len(repos))

	for _, repo := range repos {
		fmt.Printf("Name: %s\n", repo.FullName)
		fmt.Printf("URL: %s\n", repo.HTMLURL)
		fmt.Printf("Default Branch: %s\n", repo.DefaultBranch)
		fmt.Println("-------------------------")
	}
}
