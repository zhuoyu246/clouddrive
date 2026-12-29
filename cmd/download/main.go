// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package main

import (
	"github.com/example/clouddrive/internal/app"
	"log"
)

func main() {
	if err := app.Run("download"); err != nil {
		log.Fatal(err)
	}
}
