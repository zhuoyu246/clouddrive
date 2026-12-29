// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package transport

import (
	"encoding/json"
	"testing"
)

func TestSignature(t *testing.T) {
	auth, err := NewAuthenticator("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	c := Command{Version: 1, Operation: "file.get", UserID: "user", Data: json.RawMessage("{}")}
	auth.Sign(&c, "database")
	changed := c
	changed.UserID = "other"
	if auth.Verify(changed, "database") == nil {
		t.Fatal("accepted modified command")
	}
	if auth.Verify(c, "upload") == nil {
		t.Fatal("accepted wrong target")
	}
	if err = auth.Verify(c, "database"); err != nil {
		t.Fatal(err)
	}
	if auth.Verify(c, "database") == nil {
		t.Fatal("accepted replay")
	}
}
