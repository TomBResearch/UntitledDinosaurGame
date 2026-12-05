// Command dataval validates the game content in data/ and can emit the client-safe subset (ADR 0011).
//
//	go run ./cmd/dataval -data ../data                          # validate only
//	go run ./cmd/dataval -data ../data -emit-client ../client/data
//	go run ./cmd/dataval -data ../data -check-wiki ../wiki      # fail if a generated wiki table is stale
//	go run ./cmd/dataval -data ../data -emit-wiki ../wiki       # rewrite the generated wiki tables
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
)

func main() {
	dataDir := flag.String("data", "../data", "the data/ directory")
	emitClient := flag.String("emit-client", "", "if set, write the client-safe data to this directory")
	emitWiki := flag.String("emit-wiki", "", "if set, rewrite the generated tables in this wiki/ directory")
	checkWiki := flag.String("check-wiki", "", "if set, fail if the generated tables in this wiki/ directory are stale")
	flag.Parse()

	c, err := content.Load(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "data/ is invalid:\n%v\n", err)
		os.Exit(1)
	}
	if *emitClient != "" {
		if err := c.EmitClient(*emitClient); err != nil {
			fmt.Fprintf(os.Stderr, "emit client data: %v\n", err)
			os.Exit(1)
		}
	}
	if *emitWiki != "" {
		changed, err := c.EmitWiki(*emitWiki)
		if err != nil {
			fmt.Fprintf(os.Stderr, "emit wiki tables: %v\n", err)
			os.Exit(1)
		}
		for _, name := range changed {
			fmt.Printf("wrote %s/%s\n", *emitWiki, name)
		}
	}
	if *checkWiki != "" {
		stale, err := c.StaleWiki(*checkWiki)
		if err != nil {
			fmt.Fprintf(os.Stderr, "check wiki tables: %v\n", err)
			os.Exit(1)
		}
		if len(stale) > 0 {
			fmt.Fprintf(os.Stderr, "generated wiki tables are stale in %v: run tools/emit-wiki.sh and commit the result\n", stale)
			os.Exit(1)
		}
	}
	fmt.Printf("data/ ok: %d skills, %d items, %d nodes, %d creatures, %d NPCs, max level %d, %d regions, content hash %s\n", len(c.Skills), len(c.Items.All()), len(c.Nodes.All()), len(c.Creatures.All()), len(c.Dialogue.NPCs()), c.Progression.MaxLevel, len(c.Regions), c.Hash[:12])
}
