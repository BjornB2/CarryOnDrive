// Command inventory validates a local OPDS snapshot using the launcher's parser.
package main

import (
	"carryondrive/internal/library"
	"carryondrive/internal/wiki"
	"crypto/sha256"
	"encoding/json"
	"log"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: inventory kiwix.xml")
	}
	if os.Args[1] == "--documents" {
		books, err := library.BuiltinDocuments()
		if err != nil {
			log.Fatal(err)
		}
		if err = json.NewEncoder(os.Stdout).Encode(books); err != nil {
			log.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	books, err := wiki.Parse(b)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%d editions, SHA256 %x", len(books), sha256.Sum256(b))
	if err = json.NewEncoder(os.Stdout).Encode(books); err != nil {
		log.Fatal(err)
	}
}
