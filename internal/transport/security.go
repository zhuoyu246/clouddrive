// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package transport

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

const signatureWindow = time.Minute

// Authenticator signs internal commands and rejects replay within this process.
type Authenticator struct {
	key       []byte
	mu        sync.Mutex
	seen      map[string]int64
	nextSweep int64
}

func NewAuthenticator(key string) (*Authenticator, error) {
	if len(key) < 32 {
		return nil, fmt.Errorf("RPC_SIGNING_KEY must contain at least 32 bytes")
	}
	return &Authenticator{key: []byte(key), seen: make(map[string]int64)}, nil
}
func (a *Authenticator) signature(c Command) string {
	c.Signature = ""
	data, _ := json.Marshal(c)
	mac := hmac.New(sha256.New, a.key)
	_, _ = mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
func (a *Authenticator) Sign(c *Command, target string) {
	c.Target = target
	c.Timestamp = time.Now().Unix()
	c.Nonce = uuid.NewString()
	c.Signature = a.signature(*c)
}
func (a *Authenticator) Verify(c Command, target string) error {
	now := time.Now().Unix()
	if c.Target != target || c.Nonce == "" || c.Timestamp < now-int64(signatureWindow.Seconds()) || c.Timestamp > now+int64(signatureWindow.Seconds()) {
		return fmt.Errorf("invalid RPC identity")
	}
	if subtle.ConstantTimeCompare([]byte(c.Signature), []byte(a.signature(c))) != 1 {
		return fmt.Errorf("invalid RPC signature")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if now >= a.nextSweep {
		for nonce, expires := range a.seen {
			if expires < now {
				delete(a.seen, nonce)
			}
		}
		a.nextSweep = now + 10
	}
	if _, ok := a.seen[c.Nonce]; ok {
		return fmt.Errorf("replayed RPC request")
	}
	if len(a.seen) >= 100000 {
		return fmt.Errorf("RPC replay cache full")
	}
	a.seen[c.Nonce] = c.Timestamp + int64(signatureWindow.Seconds())
	return nil
}
