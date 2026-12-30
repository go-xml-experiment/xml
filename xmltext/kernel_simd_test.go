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
	t.Logf("SIMD vector width: %d bits (%d bytes), emulated=%t", simd.VectorBits(), width, simd.Emulated())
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

// Exercise both sides of vector boundaries and every partial load length.
func TestSIMDVectorTails(t *testing.T) {
	width := (simd.Uint8s{}).Len()
	b := bytes.Repeat([]byte{'a'}, 3*width)
	for n := width; n <= len(b); n++ {
		for _, i := range []int{width - 1, width, width + 1, n - 1} {
			if i >= n {
				continue
			}
			for _, c := range []byte{0, '&', '<', ']', '>', '"', '\'', 0x80, 0xff} {
				b[i] = c
				want := plainExact(b[:n])
				if c == '<' {
					want = i
				}
				if got := scanPrefix(b[:n], '<'); got > want || want-got >= 16 {
					t.Fatalf("scan length=%d byte=%x at %d: got %d, want %d", n, c, i, got, want)
				}
				if got, want := escPrefix(b[:n]), escExact(b[:n]); got > want || want-got >= 16 {
					t.Fatalf("escape length=%d byte=%x at %d: got %d, want %d", n, c, i, got, want)
				}
				b[i] = 'a'
			}
		}
	}
}
