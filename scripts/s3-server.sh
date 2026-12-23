#!/usr/bin/env bash
# Starts a throwaway S3 server (RustFS) on 127.0.0.1:${PORT:-9000} and creates the given buckets.
# Uses AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY as its credentials. Stop it with: docker rm -fv s3lo-s3
set -euo pipefail
: "${AWS_ACCESS_KEY_ID:?set any test value}" "${AWS_SECRET_ACCESS_KEY:?set any test value of 8+ characters}"
URL=http://127.0.0.1:${PORT:-9000}
docker run -d --name "${NAME:-s3lo-s3}" -p "127.0.0.1:${PORT:-9000}:9000" \
  -e RUSTFS_ACCESS_KEY="$AWS_ACCESS_KEY_ID" -e RUSTFS_SECRET_KEY="$AWS_SECRET_ACCESS_KEY" rustfs/rustfs:1.1.0 /data >/dev/null
for bucket in "$@"; do
  curl -sf --retry 30 --retry-delay 1 --retry-all-errors -o /dev/null -X PUT \
    --aws-sigv4 aws:amz:us-east-1:s3 -u "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" "$URL/$bucket" || { docker logs "${NAME:-s3lo-s3}" 2>&1 | tail -3 >&2; exit 1; }
  echo "$URL/$bucket"
done
