// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build go1.28 && goexperiment.simdstable && (amd64 || arm64) && !xmlnosimd

package xmltext

import (
	"bytes"
	"simd"
	"testing"
)

func TestSIMDTextWidth(t *testing.T) {
	width := (simd.Uint8s{}).Len()
	t.Logf("SIMD vector width: %d bytes", width)
	b := bytes.Repeat([]byte("한글A"), width)
	if got := plain3Prefix(b); got < width {
		t.Fatalf("only %d bytes consumed from valid text", got)
	}
	// A malformed byte must never be skipped, even across vector boundaries.
	for i := 3; i < 3+3*width; i++ {
		original := b[i]
		for c := range 256 {
			b[i] = byte(c)
			n := plain3Prefix(b)
			for j := 0; j < n; {
				switch {
				case b[j] >= ' ' && scanClass[b[j]] == cNormal:
					j++
				case plain3(b[j:n]):
					j += 3
				default:
					t.Fatalf("byte %02x at %d: prefix of %d skipped invalid text at %d", c, i, n, j)
				}
			}
		}
		b[i] = original
	}
}
