package chunkstore

import (
	"crypto/sha256"
	"encoding/hex"
	"math/rand"
	"strconv"
	"testing"
)

// TestEncoderOutputIsFrozen is the gate on upgrading klauspost/compress.
//
// A chunk is stored under the digest of its raw bytes and never rewritten, while
// the manifest advertises the digest of the compressed stream, computed from what
// this build's encoder produces. The two only agree if every build that ever
// wrote to a bucket compresses identically. v1.20.3 and later do not match v1.20.2 and earlier: a
// push that reused older chunks published layers whose digest nothing in the
// bucket had, and every pull through `serve` or the operator failed.
//
// If this fails after a dependency bump, do not update the constant: keep the old
// version, or store differently-encoded chunks under a different key first.
func TestEncoderOutputIsFrozen(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var data []byte
	for len(data) < 4<<20 {
		switch r.Intn(4) {
		case 0:
			data = strconv.AppendInt(data, r.Int63n(5000), 10)
		case 1:
			data = append(data, "/usr/lib/node_modules/"...)
		case 2:
			data = append(data, byte(r.Intn(256)), byte(r.Intn(16)), 0, 0)
		case 3:
			from := r.Intn(len(data) + 1)
			data = append(data, data[from:min(len(data), from+r.Intn(200))]...)
		}
	}
	sum := sha256.Sum256(enc().EncodeAll(data, nil))
	const want = "d1361cc82d4374b4be987a80eddad74b326e130e50385994c7d0a04d3880a67c"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("zstd encoder output changed: got %s, want %s (see the comment above)", got, want)
	}
}
