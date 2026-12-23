package image

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The push side and the list side parse references separately; an absolute
// directory used to work for one and come out as an empty bucket for the other.
func TestBucketRefs_AgreeOnLocalDirectories(t *testing.T) {
	for in, want := range map[string]string{
		"local:///store/":           "/store",
		"local:///var/lib/store//":  "/var/lib/store",
		"local://./store":           "./store",
		"local://../a/b//team/app/": "../a/b",
	} {
		if got, _, err := ParseBucketRef(in); err != nil || got != want {
			t.Errorf("ParseBucketRef(%q) = %q, %v; want %q", in, got, err, want)
		}
		if got, _, err := ParseConfigRef(in); err != nil || got != want {
			t.Errorf("ParseConfigRef(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, _, err := ParseBucketRef("s3:///x"); err == nil {
		t.Error("empty bucket accepted")
	}
}

func TestParseOCIRef_Digest(t *testing.T) {
	d := "sha256:" + strings.Repeat("a", 64)
	for _, in := range []string{"alpine@" + d, "alpine:3.20@" + d} {
		_, img, tag, err := parseOCIRef(in)
		if err != nil || img != "library/alpine" || tag != d {
			t.Errorf("parseOCIRef(%q) = %q, %q, %v", in, img, tag, err)
		}
	}
	if _, _, _, err := parseOCIRef("alpine@sha256:short"); err == nil {
		t.Error("malformed digest accepted")
	}
}

func TestScanLayerTar_ReadsGzip(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "etc/v", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("ok"))
	tw.Close()
	zw.Close()
	p := filepath.Join(t.TempDir(), "layer")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res, _, _, err := scanLayerTar(p, "etc/v", nil)
	if err != nil || res == nil || string(res.Data) != "ok" {
		t.Fatalf("got %v, %v", res, err)
	}
}
