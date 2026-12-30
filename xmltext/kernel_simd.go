// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build go1.28 && goexperiment.simdstable && (amd64 || arm64) && !xmlnosimd

package xmltext

import "simd"

const plainRun = 2 // consecutive ASCII words before switching to the long scan
const simdKernels = true

// Only a short final block needs zero padding. Both scans stop at zero.
func loadBlock(b []byte) (simd.Uint8s, int) {
	n := (simd.Uint8s{}).Len()
	if len(b) >= n {
		return simd.LoadUint8s(b), n
	}
	return simd.LoadUint8sPart(b)
}

// plainPrefix returns the length of the leading run of bytes of b that need
// no attention from the text scanner: ASCII 0x20..0x7f other than '&' and
// ']'.
func plainPrefix(b []byte) int {
	return scanPrefix(b, '&')
}

// scanPrefix also stops at '<' when the end of the text is unknown.
func scanPrefix(b []byte, stop byte) int {
	lo := simd.BroadcastUint8s(0x20)
	hi := simd.BroadcastUint8s(0x7f)
	amp := simd.BroadcastUint8s('&')
	rb := simd.BroadcastUint8s(']')
	extra := simd.BroadcastUint8s(stop)
	i := 0
	for len(b)-i >= 16 {
		x, n := loadBlock(b[i:])
		bad := x.Less(lo).Or(x.Greater(hi)).Or(x.Equal(amp)).Or(x.Equal(rb)).Or(x.Equal(extra))
		if bad.Any() {
			return i + bad.TrailingZeros()
		}
		i += n
	}
	return i
}

// escPrefix returns the length of a leading run of b whose bytes can be copied
// unchanged by the Encoder in every mode: ASCII 0x20..0x7f other than & < > "
// and '.
func escPrefix(b []byte) int {
	lo := simd.BroadcastUint8s(0x20)
	hi := simd.BroadcastUint8s(0x7f)
	amp := simd.BroadcastUint8s('&')
	lt := simd.BroadcastUint8s('<')
	gt := simd.BroadcastUint8s('>')
	dq := simd.BroadcastUint8s('"')
	sq := simd.BroadcastUint8s('\'')
	i := 0
	for len(b)-i >= 16 {
		x, n := loadBlock(b[i:])
		bad := x.Less(lo).Or(x.Greater(hi)).Or(x.Equal(amp)).Or(x.Equal(lt)).Or(x.Equal(gt)).Or(x.Equal(dq)).Or(x.Equal(sq))
		if bad.Any() {
			return i + bad.TrailingZeros()
		}
		i += n
	}
	return i
}

// plain3Prefix extends an already checked three-byte rune over ordinary
// ASCII and the same three-byte sequences accepted by plain3.
func plain3Prefix(b []byte) int {
	lead := simd.BroadcastUint8s(0xc0)
	i := 3
	for len(b)-i >= lead.Len() {
		x := simd.LoadUint8s(b[i:])
		prev := simd.LoadUint8s(b[i-1:])
		prev2 := simd.LoadUint8s(b[i-2:])
		// Exactly the two bytes following each lead must be continuations.
		cont := x.GreaterEqual(simd.BroadcastUint8s(0x80)).And(x.Less(lead))
		bad := cont.Xor(prev.GreaterEqual(lead).Or(prev2.GreaterEqual(lead)))
		// Restrict leads to E1..ED and exclude UTF-16 surrogates.
		badLead := x.GreaterEqual(lead).And(x.Less(simd.BroadcastUint8s(0xe1))).Or(x.Greater(simd.BroadcastUint8s(0xed)))
		surrogate := prev.Equal(simd.BroadcastUint8s(0xed)).And(x.GreaterEqual(simd.BroadcastUint8s(0xa0)))
		stop := x.Less(simd.BroadcastUint8s(0x20)).Or(x.Equal(simd.BroadcastUint8s('<'))).
			Or(x.Equal(simd.BroadcastUint8s('&'))).Or(x.Equal(simd.BroadcastUint8s(']')))
		if bad.Or(badLead).Or(surrogate).Or(stop).Any() {
			break
		}
		i += x.Len()
	}
	// Leave a split rune to the scalar scanner.
	if b[i-1] >= 0xc0 {
		return i - 1
	}
	if b[i-2] >= 0xc0 {
		return i - 2
	}
	return i
}
