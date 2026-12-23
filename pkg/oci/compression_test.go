package oci

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// A layer must end up under the same digest whichever image store exported it.
func TestCopyWithHashStoresRawLayers(t *testing.T) {
	raw := bytes.Repeat([]byte("layer contents "), 1000)
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(raw)
	w.Close()
	enc, _ := zstd.NewWriter(nil)

	for name, data := range map[string][]byte{"raw": raw, "gzip": gz.Bytes(), "zstd": enc.EncodeAll(raw, nil)} {
		dir := t.TempDir()
		src := filepath.Join(dir, "layer")
		if err := os.WriteFile(src, data, 0o644); err != nil {
			t.Fatal(err)
		}
		digest, size, err := copyWithHash(src, dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, _ := os.ReadFile(filepath.Join(dir, digest))
		if digest != sha256Hex(raw) || size != int64(len(raw)) || !bytes.Equal(got, raw) {
			t.Errorf("%s: stored %d bytes as %s, want the raw layer", name, size, digest)
		}
	}
}
