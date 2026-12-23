package image

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"

	"github.com/OuFinx/s3lo/v3/pkg/ref"
	storage "github.com/OuFinx/s3lo/v3/pkg/storage"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"golang.org/x/sync/errgroup"
)

// copyBetweenBackends copies an image between storage backends (S3, GCS, Azure, local).
// Uses server-side CopyObject within the same bucket/scheme; streams cross-backend via temp files.
// All blobs are copied in parallel (up to 10 concurrent workers).
func copyBetweenBackends(ctx context.Context, srcRef, destRef string, opts CopyOptions) (*CopyResult, error) {
	srcParsed, err := ref.Parse(srcRef)
	if err != nil {
		return nil, fmt.Errorf("invalid source S3 reference: %w", err)
	}
	destParsed, err := ref.Parse(destRef)
	if err != nil {
		return nil, fmt.Errorf("invalid destination S3 reference: %w", err)
	}

	srcClient, err := storage.NewBackendFromRef(endpointFor(ctx, srcRef, destRef), srcRef)
	if err != nil {
		return nil, fmt.Errorf("create source storage client: %w", err)
	}
	destClient, err := storage.NewBackendFromRef(endpointFor(ctx, destRef, srcRef), destRef)
	if err != nil {
		return nil, fmt.Errorf("create destination storage client: %w", err)
	}
	if err := enforceTagWritePolicy(ctx, destClient, destParsed, opts.Force); err != nil {
		return nil, err
	}

	manifestKey := srcParsed.ManifestsPrefix() + "manifest.json"
	manifestData, err := srcClient.GetObject(ctx, srcParsed.Bucket, manifestKey)
	if err != nil {
		return nil, fmt.Errorf("fetch source manifest: %w", err)
	}

	sameBucket := srcParsed.Bucket == destParsed.Bucket && srcParsed.Scheme == destParsed.Scheme
	var blobsCopied, blobsSkipped atomic.Int64

	copyBlob := func(ctx context.Context, digest string, size int64, platform string) error {
		srcKey := "blobs/sha256/" + digest
		destKey := "blobs/sha256/" + digest
		exists, err := storage.Reuse(ctx, destClient, destParsed.Bucket, destKey)
		if err != nil {
			return fmt.Errorf("check destination blob %s: %w", short(digest), err)
		}
		if exists {
			blobsSkipped.Add(1)
			if platform != "" && opts.OnBlob != nil {
				opts.OnBlob(platform, digest, size, true)
			}
			slog.Debug("blob already exists, skipping", "digest", short(digest))
			return nil
		}
		// A chunked source has no whole-layer blob to copy, so the layer has to be
		// moved as its recipe plus chunks instead.
		copied, err := copyChunkedLayer(ctx, srcClient, destClient, srcParsed.Bucket, destParsed.Bucket, digest)
		if err != nil {
			return err
		}
		if copied {
			blobsCopied.Add(1)
			if platform != "" && opts.OnBlob != nil {
				opts.OnBlob(platform, digest, size, false)
			}
			slog.Debug("chunked layer copied", "digest", short(digest), "size", size)
			return nil
		}

		if sameBucket {
			if err := destClient.CopyObject(ctx, destParsed.Bucket, srcKey, destKey); err != nil {
				return fmt.Errorf("copy blob %s: %w", short(digest), err)
			}
		} else {
			tmp, err := os.CreateTemp("", "s3lo-copy-blob-*")
			if err != nil {
				return fmt.Errorf("create temp file for blob %s: %w", short(digest), err)
			}
			tmpName := tmp.Name()
			tmp.Close()
			defer os.Remove(tmpName)
			if err := srcClient.DownloadObjectToFile(ctx, srcParsed.Bucket, srcKey, tmpName); err != nil {
				return fmt.Errorf("download blob %s: %w", short(digest), err)
			}
			// Verify content against its digest before writing it to the destination
			// under the content-addressable key (guards against corruption in transit).
			if err := verifyFileDigest(tmpName, digest); err != nil {
				return fmt.Errorf("verify blob %s: %w", short(digest), err)
			}
			if err := destClient.UploadFile(ctx, tmpName, destParsed.Bucket, destKey, storage.StorageClassIntelligentTiering); err != nil {
				return fmt.Errorf("upload blob %s: %w", short(digest), err)
			}
		}
		blobsCopied.Add(1)
		if platform != "" && opts.OnBlob != nil {
			opts.OnBlob(platform, digest, size, false)
		}
		slog.Debug("blob copied", "digest", short(digest), "size", size)
		return nil
	}

	runParallel := func(tasks []blobTask) error {
		// Report total bytes for deterministic progress bar - only count user-facing blobs.
		if opts.OnStart != nil {
			var totalBytes int64
			for _, t := range tasks {
				if t.platform != "" {
					totalBytes += t.size
				}
			}
			opts.OnStart(totalBytes)
		}
		g, gCtx := errgroup.WithContext(ctx)
		g.SetLimit(blobConcurrency)
		for _, t := range tasks {
			t := t
			g.Go(func() error {
				return copyBlob(gCtx, t.digest, t.size, t.platform)
			})
		}
		return g.Wait()
	}

	destPrefix := destParsed.ManifestsPrefix()

	if isImageIndex(manifestData) {
		idx, err := parseIndex(manifestData)
		if err != nil {
			return nil, fmt.Errorf("parse image index: %w", err)
		}

		var selected []ocispec.Descriptor
		for _, desc := range idx.Manifests {
			if opts.Platform != "" && !matchesPlatform(desc, opts.Platform) {
				continue
			}
			selected = append(selected, desc)
		}
		if len(selected) == 0 {
			return nil, fmt.Errorf("no matching platform found (available: %s)", indexPlatformList(idx))
		}

		// Fetch all platform manifests in parallel.
		type platInfo struct {
			platform string
			data     []byte
			digest   string
		}
		platInfos := make([]platInfo, len(selected))
		{
			g, gCtx := errgroup.WithContext(ctx)
			for i, desc := range selected {
				i, desc := i, desc
				g.Go(func() error {
					d, err := requireDigest(desc.Digest, "platform manifest")
					if err != nil {
						return err
					}
					data, err := srcClient.GetObject(gCtx, srcParsed.Bucket, "blobs/sha256/"+d)
					if err != nil {
						return fmt.Errorf("fetch manifest %s: %w", platformString(desc.Platform), err)
					}
					platInfos[i] = platInfo{platformString(desc.Platform), data, d}
					return nil
				})
			}
			if err := g.Wait(); err != nil {
				return nil, err
			}
		}

		// Collect all unique blobs across platforms (deduplicated).
		seen := make(map[string]struct{})
		var tasks []blobTask
		for _, pi := range platInfos {
			if _, ok := seen[pi.digest]; !ok {
				seen[pi.digest] = struct{}{}
				tasks = append(tasks, blobTask{pi.digest, 0, ""}) // internal, not reported
			}
			var m struct {
				Config struct {
					Digest string `json:"digest"`
					Size   int64  `json:"size"`
				} `json:"config"`
				Layers []struct {
					Digest string `json:"digest"`
					Size   int64  `json:"size"`
				} `json:"layers"`
			}
			if err := json.Unmarshal(pi.data, &m); err != nil {
				return nil, fmt.Errorf("parse manifest for %s: %w", pi.platform, err)
			}
			if d := trimSHA256Prefix(m.Config.Digest); d != "" {
				if _, ok := seen[d]; !ok {
					seen[d] = struct{}{}
					tasks = append(tasks, blobTask{d, m.Config.Size, pi.platform})
				}
			}
			for _, layer := range m.Layers {
				if d := trimSHA256Prefix(layer.Digest); d != "" {
					if _, ok := seen[d]; !ok {
						seen[d] = struct{}{}
						tasks = append(tasks, blobTask{d, layer.Size, pi.platform})
					}
				}
			}
		}

		if err := runParallel(tasks); err != nil {
			return nil, err
		}

		// Write destination manifest.
		var writeManifestData []byte
		if opts.Platform != "" && len(selected) == 1 {
			writeManifestData = platInfos[0].data
		} else if opts.Platform != "" {
			filteredIdx := idx
			filteredIdx.Manifests = selected
			if writeManifestData, err = json.Marshal(filteredIdx); err != nil {
				return nil, fmt.Errorf("marshal filtered index: %w", err)
			}
		} else {
			writeManifestData = manifestData
		}
		if err := destClient.PutObject(ctx, destParsed.Bucket, destPrefix+"manifest.json", writeManifestData); err != nil {
			return nil, fmt.Errorf("write manifest.json: %w", err)
		}

		// Everything else under the tag prefix - signatures above all - has to
		// travel too. This branch used to write manifest.json and nothing else,
		// so copying a signed multi-arch image produced an unsigned one and said
		// nothing about it.
		//
		// A rewritten manifest is the exception: a signature covers the digest of
		// the bytes at manifests/<image>/<tag>/manifest.json, so once --platform
		// filters the index those bytes are different and the old signature
		// cannot verify against them. Dropping it is right; dropping it silently
		// is not, so it is counted and reported.
		rewritten := !bytes.Equal(writeManifestData, manifestData)
		dropped, err := copyManifestSidecars(ctx, srcClient, destClient, srcParsed, destParsed, sameBucket, rewritten)
		if err != nil {
			return nil, err
		}

		return &CopyResult{
			Platforms:         len(selected),
			BlobsCopied:       int(blobsCopied.Load()),
			BlobsSkipped:      int(blobsSkipped.Load()),
			SignaturesDropped: dropped,
		}, nil
	}

	// Single-arch: collect blobs, copy in parallel.
	var manifest struct {
		Config struct {
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"config"`
		Layers []struct {
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, fmt.Errorf("parse source manifest: %w", err)
	}
	var tasks []blobTask
	if d := trimSHA256Prefix(manifest.Config.Digest); d != "" {
		tasks = append(tasks, blobTask{d, manifest.Config.Size, "single"})
	}
	for _, layer := range manifest.Layers {
		if d := trimSHA256Prefix(layer.Digest); d != "" {
			tasks = append(tasks, blobTask{d, layer.Size, "single"})
		}
	}
	if err := runParallel(tasks); err != nil {
		return nil, err
	}

	// The single-arch manifest is copied byte for byte, so its digest is
	// unchanged and any signature over it still verifies.
	if err := destClient.PutObject(ctx, destParsed.Bucket, destPrefix+"manifest.json", manifestData); err != nil {
		return nil, fmt.Errorf("write manifest.json: %w", err)
	}
	if _, err := copyManifestSidecars(ctx, srcClient, destClient, srcParsed, destParsed, sameBucket, false); err != nil {
		return nil, err
	}

	return &CopyResult{
		Platforms:    1,
		BlobsCopied:  int(blobsCopied.Load()),
		BlobsSkipped: int(blobsSkipped.Load()),
	}, nil
}

// endpointFor scopes --endpoint to the S3 side of a copy. Backends without an
// endpoint reject one, which made it impossible to copy between an S3-compatible
// service and a local directory. With no S3 side at all the rejection stands.
func endpointFor(ctx context.Context, ref, other string) context.Context {
	if !strings.HasPrefix(ref, "s3://") && strings.HasPrefix(other, "s3://") {
		return storage.WithEndpoint(ctx, "")
	}
	return ctx
}

// copyManifestSidecars copies every object under the source tag prefix except
// manifest.json, which each caller has already written in whatever form it
// publishes. It returns how many signature records were deliberately left
// behind.
//
// A signature covers the manifest bytes *and* the bucket/image:tag they are
// published under, so it can only travel with a copy that changes neither.
// manifestRewritten reports the first; the destination reference tells us the
// second. Either way the signature is left behind and counted, because an image
// that claims to be signed and fails to verify is worse than one that is plainly
// unsigned.
func copyManifestSidecars(ctx context.Context, srcClient, destClient storage.Backend,
	srcParsed, destParsed ref.Reference, sameBucket, manifestRewritten bool) (int, error) {

	dropSignatures := manifestRewritten ||
		srcParsed.Bucket != destParsed.Bucket ||
		srcParsed.Image != destParsed.Image ||
		srcParsed.Tag != destParsed.Tag

	srcPrefix := srcParsed.ManifestsPrefix()
	destPrefix := destParsed.ManifestsPrefix()
	keys, err := srcClient.ListKeys(ctx, srcParsed.Bucket, srcPrefix)
	if err != nil {
		return 0, fmt.Errorf("list source manifest files: %w", err)
	}

	dropped := 0
	for _, key := range keys {
		rel := strings.TrimPrefix(key, srcPrefix)
		if rel == "manifest.json" {
			continue
		}
		if dropSignatures && strings.HasPrefix(rel, "signatures/") {
			dropped++
			continue
		}
		destKey := destPrefix + rel
		if sameBucket {
			if err := destClient.CopyObject(ctx, destParsed.Bucket, key, destKey); err != nil {
				return dropped, fmt.Errorf("copy manifest file %s: %w", rel, err)
			}
			continue
		}
		data, err := srcClient.GetObject(ctx, srcParsed.Bucket, key)
		if err != nil {
			return dropped, fmt.Errorf("download manifest file %s: %w", rel, err)
		}
		if err := destClient.PutObject(ctx, destParsed.Bucket, destKey, data); err != nil {
			return dropped, fmt.Errorf("upload manifest file %s: %w", rel, err)
		}
	}
	return dropped, nil
}
