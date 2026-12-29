// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"github.com/example/clouddrive/internal/observe"
	"github.com/example/clouddrive/internal/transport"
	"github.com/gin-gonic/gin"
	"net/http"
	"os"
	"strings"
)

type API struct {
	RPC    transport.Caller
	Secret []byte
}

func (a API) Router() *gin.Engine {
	r := gin.New()
	r.Use(observe.HTTP(), gin.Recovery())
	_ = r.SetTrustedProxies(nil)
	if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
		_ = r.SetTrustedProxies(strings.Split(proxies, ","))
	}
	r.Use(newRateLimit())
	r.Use(func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 9<<20)
		c.Next()
	})

	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.POST("/v1/register", a.account("register"))
	r.POST("/v1/login", a.account("login"))
	g := r.Group("/v1")
	g.Use(a.auth())
	g.POST("/uploads/claim", a.forward("upload", "claim"))
	g.POST("/uploads/instant", a.forward("upload", "instant"))
	g.POST("/uploads", a.forward("upload", "init"))
	g.GET("/uploads/:id", a.status)
	g.PUT("/uploads/:id/parts/:index", a.part)
	g.POST("/uploads/:id/complete", a.complete)
	g.GET("/files/:id", a.download)
	g.POST("/files/:id/transfer", a.transfer)
	g.GET("/transfers/:id", a.transferStatus)
	return r
}

func fail(c *gin.Context, status int, message string) { c.JSON(status, gin.H{"error": message}) }
