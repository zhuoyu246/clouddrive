// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package main

import (
	"log"
	"os"

	"github.com/example/clouddrive/internal/repository"
)

func main() {
	repo, err := repository.Open(os.Getenv("MYSQL_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	if err = repo.Migrate(); err != nil {
		log.Fatal(err)
	}
}
