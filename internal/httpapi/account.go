// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"github.com/example/clouddrive/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"time"
)

func (a API) account(op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var v domain.Credentials
		if c.ShouldBindJSON(&v) != nil {
			fail(c, 400, "invalid request")
			return
		}
		result, err := a.call(c, "account", op, v)
		if err != nil {
			fail(c, 400, "account request failed")
			return
		}
		if op == "login" {
			obj, ok := result.(map[string]any)
			if !ok {
				fail(c, 500, "invalid response")
				return
			}
			id, _ := obj["id"].(string)
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": id, "exp": time.Now().Add(time.Hour).Unix()}).SignedString(a.Secret)
			if err != nil {
				fail(c, 500, "token error")
				return
			}
			c.JSON(200, gin.H{"token": token})
			return
		}
		c.JSON(201, result)
	}
}
