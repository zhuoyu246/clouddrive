// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"context"
	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/domain"
	"github.com/gin-gonic/gin"
)

func (a API) call(c *gin.Context, role, op string, input any) (any, error) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), config.RequestTimeout)
	defer cancel()
	var result any
	err := a.RPC.Call(ctx, role, op, c.GetString("user"), input, &result)
	return result, err
}

func (a API) forward(role, op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var v domain.FileInput
		if c.ShouldBindJSON(&v) != nil {
			fail(c, 400, "invalid request")
			return
		}
		result, err := a.call(c, role, op, v)
		if err != nil {
			fail(c, 400, "request failed")
			return
		}
		c.JSON(200, result)
	}
}
