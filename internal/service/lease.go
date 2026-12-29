// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// holdLease renews an acquired lock and cancels work if ownership is lost.
func holdLease(parent context.Context, cache *redis.Client, key, token string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check, stop := context.WithTimeout(ctx, 5*time.Second)
				n, err := cache.Eval(check, "if redis.call('get',KEYS[1]) == ARGV[1] then return redis.call('expire',KEYS[1],300) end return 0", []string{key}, token).Int()
				stop()
				if err != nil || n != 1 {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, func() {
		cancel()
		<-done
		release, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = cache.Eval(release, "if redis.call('get',KEYS[1]) == ARGV[1] then return redis.call('del',KEYS[1]) end return 0", []string{key}, token).Err()
	}
}
