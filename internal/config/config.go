// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package config

import (
	"os"
	"time"
)

func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

const RPCName = "clouddrive."
const MaxChunk = 8 << 20
const RequestTimeout = 2 * time.Minute
