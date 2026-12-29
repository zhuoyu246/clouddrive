// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package service

import "testing"

func TestValidName(t *testing.T) {
	for _, name := range []string{"", "..", ".", "../secret", "a/b"} {
		if validName(name) {
			t.Errorf("accepted %q", name)
		}
	}
	for _, name := range []string{"report.pdf", "鐓х墖.png"} {
		if !validName(name) {
			t.Errorf("rejected %q", name)
		}
	}
}
func TestHashPattern(t *testing.T) {
	if hashPattern.MatchString("abc") || hashPattern.MatchString("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA") {
		t.Fatal("accepted invalid hash")
	}
}
