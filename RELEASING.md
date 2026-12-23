# Releasing

The routine for every version: check, analyse, update, release. Stop at the first step that fails.

## 1. Check

```bash
go vet ./... && go test -race ./...
make build && scripts/e2e.sh "local:///tmp/s3lo-e2e/store//"
export AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=test-secret AWS_REGION=us-east-1
scripts/s3-server.sh s3lo-e2e && scripts/e2e.sh s3://s3lo-e2e/ http://127.0.0.1:9000
```

CI runs the same on every pull request. What it does not cover, check by hand when the change touches it: real AWS S3 (KMS signing, storage classes, buckets in other regions), GCS and Azure.

```bash
scripts/e2e.sh s3://my-test-bucket/     # a throwaway bucket, with AWS credentials in the environment
```

## 2. Analyse

- **Known vulnerabilities:** `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`
- **Outdated dependencies:** `go list -m -u -f '{{if not .Indirect}}{{if .Update}}{{.}}{{end}}{{end}}' all`
- **Compatibility:** push with the previous release, then push an edited image and pull both through `serve` with the new build. Buckets outlive versions, so a new version must read, extend and serve what an old one wrote.
- **Version number:** a storage format or Go API break is a major version, a new flag or behaviour is minor, anything else is a patch.

## 3. Update

```bash
go get -u ./... && go get github.com/klauspost/compress@v1.20.2 && go mod tidy
go test ./pkg/chunkstore/ -run TestEncoderOutputIsFrozen
```

**Never let `klauspost/compress` go above v1.20.2.** `serve` rebuilds a layer by compressing its chunks again and the bytes have to match the digest stored at push time. Later versions produce different bytes, so images already in buckets stop pulling. The test above catches it.

Then update `ROADMAP.md` and the docs, open a pull request, and merge it when CI is green.

## 4. Release

Dry run first, it builds everything and publishes nothing:

```bash
goreleaser release --snapshot --clean
```

Then tag `main`. The tag starts the release workflow, which publishes the binaries, the checksums and the Homebrew formula:

```bash
git switch main && git pull --ff-only
git tag vX.Y.Z && git push origin vX.Y.Z
```

Check the result as a user would:

```bash
gh release view vX.Y.Z
curl -sSL https://raw.githubusercontent.com/OuFinx/s3lo/main/install.sh | sh && s3lo version
brew update && brew upgrade s3lo && s3lo version
```

s3lo-operator uses this repository as a library, so it is released after s3lo. The GitHub Action installs the latest release by default, so it picks a new version up on its own.

## If a release is bad

Do not move or reuse a tag: the Go module proxy keeps the first content forever. Fix it and release the next patch. Until then, mark the previous version as latest, which is what the installer and the action follow:

```bash
gh release edit vX.Y.Z --prerelease
gh release edit vPREVIOUS --latest
```

For Homebrew, revert the formula commit in the tap. For the Go module, add a `retract` line to `go.mod` in the next patch.
