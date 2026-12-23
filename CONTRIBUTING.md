# Contributing to s3lo

Thanks for your interest in contributing to s3lo!

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR-USERNAME/s3lo.git`
3. Create a branch: `git checkout -b my-feature`
4. Make your changes
5. Run tests: `go test ./...`
6. Commit and push
7. Open a Pull Request

## Development

### Prerequisites

- Go, the version in `go.mod`
- Docker, `jq`, `crane` and `cosign` for the end-to-end tests. No cloud account is needed

### Build

```bash
make build
```

### Test

```bash
make test          # unit tests

make build         # then every command against a plain folder
scripts/e2e.sh "local:///tmp/s3lo-e2e/store//"

export AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=test-secret AWS_REGION=us-east-1
scripts/s3-server.sh s3lo-e2e       # a local S3 server in Docker, with one bucket
scripts/e2e.sh s3://s3lo-e2e/ http://127.0.0.1:9000
```

`scripts/demo.sh` records the README GIF.

### Project Structure

```
s3lo/
├── cmd/s3lo/        # CLI commands (cobra)
├── pkg/
│   ├── ref/         # image reference parser (s3://, gs://, az://, local://)
│   ├── storage/     # storage backends
│   ├── chunkstore/  # chunking, recipes, reassembly
│   ├── oci/         # OCI image layout operations
│   ├── image/       # push, pull, copy, clean, sign and the rest
│   └── serve/       # registry server
├── scripts/         # end-to-end test, local S3 server, demo
└── .goreleaser.yml  # release configuration
```

### Code Style

- Follow standard Go conventions
- Run `go vet ./...` before submitting
- Keep functions focused and small
- Write tests for new functionality

## Reporting Issues

- Use GitHub Issues
- Include Go version, OS, and s3lo version (`s3lo version`)
- Include the full error message
- Include steps to reproduce

## Pull Requests

- Keep PRs focused on a single change
- Update tests for new functionality
- Update README if adding user-facing features
- Reference related issues in the PR description
