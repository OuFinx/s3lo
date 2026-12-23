# s3lo

**Your S3 bucket is already a container registry.** Push, pull, sign and serve images from S3, GCS, Azure Blob, MinIO or a plain folder. No registry to run, and a small edit uploads a few megabytes instead of the whole layer.

![Pushing two versions of an image to a folder, reading one file from it and serving it as a registry](docs/assets/demo.gif)

[![CI](https://github.com/OuFinx/s3lo/actions/workflows/ci.yml/badge.svg)](https://github.com/OuFinx/s3lo/actions/workflows/ci.yml)
[![Release](https://github.com/OuFinx/s3lo/actions/workflows/release.yml/badge.svg)](https://github.com/OuFinx/s3lo/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/OuFinx/s3lo)](https://goreportcard.com/report/github.com/OuFinx/s3lo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

## Try it in a minute, no cloud account

```bash
curl -sSL https://raw.githubusercontent.com/OuFinx/s3lo/main/install.sh | sh

s3lo push myapp:v1.0 local://./store/myapp:v1.0     # a folder is a store
s3lo serve local://./store/ &                       # and a registry
docker pull localhost:5000/myapp:v1.0
```

Swap `local://./store/` for `s3://my-bucket/` and nothing else changes. Also available through [Homebrew, Go and as plain binaries](#install).

## Why s3lo?

| | ECR | s3lo |
|---|---|---|
| **Re-push after editing one file** | whole layer again | the chunks around it, a few MB |
| **Deduplication** | whole layers | content-defined chunks, bucket-wide |
| **Read one file out of an image** | pull the layer holding it | fetch the chunks holding it (`s3lo cat`) |
| **First push, 1.8 GB image** | 58.9 s | 42.7 s |
| **Cold pull, 1.8 GB image** | 15.65 s | 15.14 s |
| **Storage price** | $0.10/GB/month | $0.023/GB/month (S3 Standard, us-east-1) |
| **To manage** | lifecycle policies, permissions | a bucket |
| **Runs on** | AWS | AWS S3, GCS, Azure Blob, MinIO, R2, Ceph, a folder |

### Measured numbers

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/bench-dedup-dark.svg">
  <img alt="Re-push after editing one file: 4.2 MB uploaded regardless of layer size, 96.1% to 99.8% deduplicated" src="docs/assets/bench-dedup-light.svg">
</picture>

A registry re-uploads the whole layer for this edit. s3lo re-uploads the one
chunk that changed - the same 4.2 MB whether the layer is 108 MB or 1.8 GB.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/bench-push-dark.svg">
  <img alt="First push: s3lo 1.8s/9.1s/23.3s/42.7s against ECR 5.3s/20.6s/38.4s/58.9s" src="docs/assets/bench-push-light.svg">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/bench-pull-dark.svg">
  <img alt="Cold pull: s3lo 0.80s/2.83s/8.11s/15.14s against ECR 1.46s/4.81s/9.87s/15.65s" src="docs/assets/bench-pull-light.svg">
</picture>

Measured on a `c6id.xlarge` in us-east-1, containerd via `crictl`, layers on
local NVMe, median of three cold pulls. Payloads built from real Python wheels
(gzip 2.15x, zstd 2.69x).

| Payload | Pull ECR | Pull s3lo | Push ECR | Push s3lo | Re-push s3lo |
|---|---|---|---|---|---|
| 99 MB | 1.46 s | 0.80 s | 5.3 s | 1.8 s | 4.2 MB (96.1% dedup) |
| 499 MB | 4.81 s | 2.83 s | 20.6 s | 9.1 s | 4.2 MB (99.2%) |
| 999 MB | 9.87 s | 8.11 s | 38.4 s | 23.3 s | 4.2 MB (99.6%) |
| 1795 MB | 15.65 s | 15.14 s | 58.9 s | 42.7 s | 4.2 MB (99.8%) |

`serve` hands containerd the stored chunks untouched - a valid zstd stream,
since zstd frames concatenate - so containerd decompresses exactly as it does
for any registry, and s3lo moves 5-7% fewer bytes than ECR does. The pull margin
is widest on small images and closes to a tie at 1.8 GB, where both sides are
bound by decompressing and unpacking the layer rather than by fetching it.

This is one node pulling one image, which is what a pod start is. It says
nothing about registry behaviour under simultaneous scale-out - that was not
tested and is not claimed.

## Install

**Quick install (recommended):**
```bash
curl -sSL https://raw.githubusercontent.com/OuFinx/s3lo/main/install.sh | sh
```

**Homebrew (macOS/Linux):**
```bash
brew install OuFinx/tap/s3lo
```

**Manual download:**

<details>
<summary>Platform-specific binaries</summary>

**macOS (Apple Silicon):**
```bash
curl -Lo s3lo.tar.gz https://github.com/OuFinx/s3lo/releases/latest/download/s3lo_darwin_arm64.tar.gz
tar xzf s3lo.tar.gz && sudo mv s3lo /usr/local/bin/
```

**macOS (Intel):**
```bash
curl -Lo s3lo.tar.gz https://github.com/OuFinx/s3lo/releases/latest/download/s3lo_darwin_amd64.tar.gz
tar xzf s3lo.tar.gz && sudo mv s3lo /usr/local/bin/
```

**Linux (amd64):**
```bash
curl -Lo s3lo.tar.gz https://github.com/OuFinx/s3lo/releases/latest/download/s3lo_linux_amd64.tar.gz
tar xzf s3lo.tar.gz && sudo mv s3lo /usr/local/bin/
```

**Linux (arm64):**
```bash
curl -Lo s3lo.tar.gz https://github.com/OuFinx/s3lo/releases/latest/download/s3lo_linux_arm64.tar.gz
tar xzf s3lo.tar.gz && sudo mv s3lo /usr/local/bin/
```

**From source:**
```bash
go install github.com/OuFinx/s3lo/v3/cmd/s3lo@latest
```

</details>

**Shell completion:**
```bash
s3lo completion zsh  > "${fpath[1]}/_s3lo"       # zsh
s3lo completion bash > /etc/bash_completion.d/s3lo
s3lo completion fish > ~/.config/fish/completions/s3lo.fish
```

## Usage

```bash
# Push a local Docker image to S3
s3lo push myapp:v1.0 s3://my-bucket/myapp:v1.0

# Pull from S3 into local Docker
s3lo pull s3://my-bucket/myapp:v1.0

# Copy from any registry - bare names work just like docker pull
s3lo copy alpine:latest s3://my-bucket/alpine:latest
s3lo copy nginx:1.25 s3://my-bucket/nginx:1.25
s3lo copy 123456789.dkr.ecr.us-east-1.amazonaws.com/myapp:v1.0 s3://my-bucket/myapp:v1.0
s3lo copy s3://source-bucket/myapp:v1.0 s3://dest-bucket/myapp:v1.0

# List images in a bucket
s3lo list s3://my-bucket/

# Inspect image metadata
s3lo inspect s3://my-bucket/myapp:v1.0

# Read one file out of an image, fetching only the chunks that hold it
s3lo cat s3://my-bucket/myapp:v1.0 /etc/os-release

# Show storage stats and deduplication savings
s3lo stats s3://my-bucket/

# Delete a tag
s3lo delete s3://my-bucket/myapp:v1.0

# Configure lifecycle rules (keep last 10 tags, max 90 days)
s3lo config set s3://my-bucket/ lifecycle.keep_last=10 lifecycle.max_age=90d

# Clean old tags and unreferenced blobs (dry run by default)
s3lo clean s3://my-bucket/
s3lo clean s3://my-bucket/ --confirm

# Enable per-image tag immutability
s3lo config set s3://my-bucket/myapp immutable=true

# Sign an image with AWS KMS (FIPS 140-2, CloudTrail audit log)
s3lo sign s3://my-bucket/myapp:v1.0 --key awskms:///alias/release-signer

# Sign with a local key file
COSIGN_PASSWORD=secret s3lo sign s3://my-bucket/myapp:v1.0 --key cosign.key

# Verify a signature (exit 0 = valid, 1 = invalid/missing, 2 = infra error)
s3lo verify s3://my-bucket/myapp:v1.0 --key awskms:///alias/release-signer
s3lo verify s3://my-bucket/myapp:v1.0 --key cosign.pub --output json

# --- Google Cloud Storage ---
s3lo push myapp:v1.0 gs://my-gcs-bucket/myapp:v1.0
s3lo pull gs://my-gcs-bucket/myapp:v1.0
s3lo list gs://my-gcs-bucket/

# --- Azure Blob Storage ---
AZURE_STORAGE_ACCOUNT=mystorageaccount s3lo push myapp:v1.0 az://my-container/myapp:v1.0
AZURE_STORAGE_ACCOUNT=mystorageaccount s3lo pull az://my-container/myapp:v1.0

# --- S3-compatible (MinIO, Cloudflare R2, Ceph) ---
s3lo push myapp:v1.0 s3://my-bucket/myapp:v1.0 --endpoint http://localhost:9000
s3lo pull s3://my-bucket/myapp:v1.0 --endpoint http://localhost:9000

# --- Local storage (no cloud account needed) ---

# No setup step - the layout is created on the first push
s3lo push myapp:v1.0 local://./local-s3/myapp:v1.0
s3lo pull local://./local-s3/myapp:v1.0
s3lo list local://./local-s3/

# A deeper folder: "//" marks where the store ends and the image name begins
s3lo push myapp:v1.0 local:///var/lib/images//myapp:v1.0
```

## How It Works

```mermaid
flowchart LR
  docker[Docker] -- push --> cut[cut layers into chunks]
  registry[Any registry] -- copy --> store
  cut -- "only new chunks" --> store[("bucket or folder")]
  store -- pull --> docker2[Docker]
  store -- serve --> clients["docker, containerd, podman"]
```

Everything is stored under the hash of its content, so the same bytes are never uploaded twice, whichever image they belong to:

```
s3://my-bucket/
  manifests/myapp/v1.0/manifest.json   one small object per tag
  chunks/sha256/...                    pieces of layers, about 4 MB each, shared by all images
  recipes/sha256/...                   which chunks make up a layer
  blobs/sha256/...                     configs, small layers, layers copied from a registry
  s3lo.yaml                            settings: retention, immutable tags
```

- **Push** exports the image from Docker, cuts each layer where the content suggests it, and uploads the chunks the store does not have.
- **Pull** fetches chunks in parallel, checks every hash and loads the image into Docker.
- **Serve** answers the standard registry protocol, so any client can pull without s3lo installed.

More in [How It Works](https://oufinx.github.io/s3lo/concepts/how-it-works/) and [Chunked Storage](https://oufinx.github.io/s3lo/concepts/chunking/).

## Kubernetes

[s3lo-operator](https://github.com/OuFinx/s3lo-operator) runs the same registry on every node, so a pod can use `image: s3.local/my-bucket/myapp:v1.0`.

## Authentication

s3lo uses the standard credential chain for each cloud:

- **AWS S3**: standard AWS credentials chain - environment variables, `~/.aws/credentials`, IAM instance profiles, SSO, etc.
- **GCS**: Application Default Credentials - `GOOGLE_APPLICATION_CREDENTIALS`, `gcloud auth application-default login`, or attached service account.
- **Azure Blob**: `DefaultAzureCredential` - service principal env vars, `az login`, or managed identity. Set `AZURE_STORAGE_ACCOUNT` to your storage account name.
- **S3-compatible**: same as AWS - set `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` for the target service, and pass `--endpoint`.

### AWS S3 - Minimum IAM Policy

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "s3:GetObject",
        "s3:PutObject",
        "s3:DeleteObject",
        "s3:ListBucket",
        "s3:GetBucketLocation"
      ],
      "Resource": [
        "arn:aws:s3:::YOUR-BUCKET",
        "arn:aws:s3:::YOUR-BUCKET/*"
      ]
    }
  ]
}
```

`s3:DeleteObject` is only needed by `delete` and `clean` - without it every other
command still works, and those two fail with `AccessDenied`. Drop it for a
push-only CI role.

For read-only access (pull only), remove `s3:PutObject` and `s3:DeleteObject`.

## CI Integration

### GitHub Actions

```yaml
permissions:
  id-token: write
  contents: read

steps:
  - uses: OuFinx/s3lo-action@v1
    with:
      role-to-assume: arn:aws:iam::123456789012:role/my-role
      aws-region: us-east-1
  - run: s3lo push myapp:${{ github.sha }} s3://my-bucket/myapp:${{ github.sha }}
```

### GitLab CI

```yaml
push-image:
  script:
    - curl -sSL https://raw.githubusercontent.com/OuFinx/s3lo/main/install.sh | sh
    - s3lo push myapp:${CI_COMMIT_SHA} s3://my-bucket/myapp:${CI_COMMIT_SHA}
```

## Use as a Go Library

s3lo exposes its core packages for use in other tools:

```go
import (
    "github.com/OuFinx/s3lo/v3/pkg/ref"     // Parse s3://, gs://, az://, local:// references
    "github.com/OuFinx/s3lo/v3/pkg/oci"     // OCI manifest parsing, Docker export/import
    "github.com/OuFinx/s3lo/v3/pkg/storage" // Storage client (S3, GCS, Azure Blob, local)
    "github.com/OuFinx/s3lo/v3/pkg/image"   // High-level push/pull/list/inspect
)
```

All public APIs accept `context.Context` for cancellation and timeout support.

## Documentation

See the [documentation site](https://oufinx.github.io/s3lo/) for the full reference: all commands with detailed flags and examples, S3 storage layout, deduplication mechanics, IAM policies, Go library usage, CI integration patterns, and FAQ.

For the background story behind the project, read [How I Built an Alternative to Docker Registries Using Just an S3 Bucket](https://tutoria.dev/posts/s3lo-alternative-docker-registry/).

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

Looking for somewhere to start? The [open issues](https://github.com/OuFinx/s3lo/issues)
are the shortlist; anything labelled `good first issue` is small and
self-contained. If the tracker is empty, the two most useful things are raising
test coverage on `pkg/storage` and `pkg/oci` - the packages that move the bytes
and are the least tested - and the items under "Next" in [ROADMAP.md](ROADMAP.md).

## License

[MIT](LICENSE)
