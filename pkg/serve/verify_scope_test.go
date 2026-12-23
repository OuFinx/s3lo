package serve

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OuFinx/s3lo/v3/pkg/ref"
	sigsig "github.com/sigstore/sigstore/pkg/signature"
)

// A signature is for one tag. Once that tag had been pulled, the verifier used
// to accept the same manifest under any other name, signed or not. And a signed
// index has to carry the platform manifests it lists, which clients fetch by digest.
func TestVerifier_ScopeIsTheTagPlusItsIndexChildren(t *testing.T) {
	ctx := context.Background()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	sv, err := sigsig.LoadECDSASignerVerifier(key, crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	v, err := newVerifierFromCosign(sv)
	if err != nil {
		t.Fatal(err)
	}

	child := "sha256:" + strings.Repeat("c", 64)
	manifest := []byte(`{"schemaVersion":2,"manifests":[{"digest":"` + child + `"}]}`)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(manifest))
	sig, err := sv.SignMessage(strings.NewReader(string(ref.SigningPayload("b", "app", "v1", digest))))
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := json.Marshal(signatureRecord{SchemaVersion: signatureSchemaVersion, Digest: digest,
		Signature: base64.StdEncoding.EncodeToString(sig)})
	b := newFakeBackend()
	b.set("b", "manifests/app/v1/signatures/"+v.slug+".json", rec)

	if v.IsVerified(child) {
		t.Error("child trusted before its index was verified")
	}
	if err := v.Check(ctx, b, "b", "app", "v1", manifest); err != nil {
		t.Fatalf("signed tag: %v", err)
	}
	if err := v.Check(ctx, b, "b", "app", "other", manifest); !errors.Is(err, ErrNotSigned) {
		t.Errorf("unsigned tag with the same content: got %v, want ErrNotSigned", err)
	}
	if !v.IsVerified(child) {
		t.Error("platform manifest of a signed index refused")
	}
}

// A restart must not make a cached manifest younger than it is.
func TestDiskCache_RestartDoesNotExtendTTL(t *testing.T) {
	dir := t.TempDir()
	c := NewDiskCache(10, time.Hour, dir)
	c.PutManifest("k", []byte("x"))
	written := time.Now().Add(-59 * time.Minute)
	if err := os.Chtimes(c.diskPath("k"), written, written); err != nil {
		t.Fatal(err)
	}
	restarted := NewDiskCache(10, time.Hour, dir)
	if _, ok := restarted.Manifest("k"); !ok {
		t.Fatal("entry within its ttl not served")
	}
	if left := time.Until(restarted.entries["k"].expiresAt); left > 2*time.Minute {
		t.Errorf("entry has %s left, want about a minute", left)
	}
}
