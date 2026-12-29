// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package httpapi

import (
	"crypto/subtle"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func (a API) auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if len(raw) < 8 || subtle.ConstantTimeCompare([]byte(raw[:7]), []byte("Bearer ")) != 1 {
			fail(c, 401, "unauthorized")
			c.Abort()
			return
		}
		token, err := jwt.Parse(raw[7:], func(t *jwt.Token) (any, error) { return a.Secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil || !token.Valid {
			fail(c, 401, "unauthorized")
			c.Abort()
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			fail(c, 401, "unauthorized")
			c.Abort()
			return
		}
		id, err := claims.GetSubject()
		if err != nil || id == "" {
			fail(c, 401, "unauthorized")
			c.Abort()
			return
		}
		c.Set("user", id)
		c.Next()
	}
}
