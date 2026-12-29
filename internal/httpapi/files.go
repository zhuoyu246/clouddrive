// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"context"
	"fmt"
	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/domain"
	"github.com/example/clouddrive/internal/service"
	"github.com/gin-gonic/gin"
	"mime"
)

func (a API) transfer(c *gin.Context) {
	var v domain.FileInput
	if c.ShouldBindJSON(&v) != nil {
		fail(c, 400, "invalid request")
		return
	}
	v.ID = c.Param("id")
	result, err := a.call(c, "transfer", "enqueue", v)
	if err != nil {
		fail(c, 400, "transfer failed")
		return
	}
	c.JSON(202, result)
}

func (a API) download(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), config.RequestTimeout)
	defer cancel()
	var first service.RangeResult
	if err := a.RPC.Call(ctx, "download", "read", c.GetString("user"), service.RangeRequest{ID: c.Param("id")}, &first); err != nil {
		fail(c, 404, "file unavailable")
		return
	}
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": first.File.Name}))
	c.Header("Content-Length", fmt.Sprint(first.File.Size))
	var offset int64
	part := first
	for {
		n, err := c.Writer.Write(part.Data)
		offset += int64(n)
		if err != nil || offset >= first.File.Size || n == 0 {
			return
		}
		if err = a.RPC.Call(ctx, "download", "read", c.GetString("user"), service.RangeRequest{ID: c.Param("id"), Offset: offset}, &part); err != nil {
			return
		}
	}
}

func (a API) transferStatus(c *gin.Context) {
	result, err := a.call(c, "transfer", "status", domain.FileInput{ID: c.Param("id")})
	if err != nil {
		fail(c, 404, "transfer unavailable")
		return
	}
	c.JSON(200, result)
}
