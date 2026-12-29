// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"github.com/example/clouddrive/internal/config"
	"github.com/example/clouddrive/internal/domain"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strconv"
)

func (a API) status(c *gin.Context) { a.uploadAction(c, "status") }

func (a API) complete(c *gin.Context) { a.uploadAction(c, "complete") }

func (a API) uploadAction(c *gin.Context, op string) {
	result, err := a.call(c, "upload", op, domain.FileInput{UploadID: c.Param("id")})
	if err != nil {
		fail(c, 400, "upload request failed")
		return
	}
	c.JSON(200, result)
}

func (a API) part(c *gin.Context) {
	i, err := strconv.Atoi(c.Param("index"))
	if err != nil {
		fail(c, 400, "invalid index")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, config.MaxChunk))
	if err != nil {
		fail(c, 413, "invalid part")
		return
	}
	result, err := a.call(c, "upload", "part", domain.FileInput{UploadID: c.Param("id"), Index: i, Data: data})
	if err != nil {
		fail(c, 400, "part upload failed")
		return
	}
	c.JSON(200, result)
}
