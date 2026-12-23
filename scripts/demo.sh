#!/usr/bin/env bash
# Records docs/assets/demo.gif. Needs docker and vhs; everything stays in a temp directory.
set -euo pipefail
cd "$(dirname "$0")/.."
WORK=$(mktemp -d)
trap 'docker rmi -f myapp:1.0 myapp:1.1 >/dev/null 2>&1 || true; rm -r "$WORK"' EXIT

go build -o "$WORK/bin/s3lo" ./cmd/s3lo
# One big layer, the case a registry handles worst: between 1.0 and 1.1 one small file changes.
BASE=public.ecr.aws/docker/library/python:3.12-slim
mkdir "$WORK/app"
docker run --rm "$BASE" tar -cC /usr --exclude=__pycache__ lib local/lib | tar -xC "$WORK/app"
printf 'FROM %s\nCOPY app /app\n' "$BASE" >"$WORK/Dockerfile"
for v in 1.0 1.1; do
  echo "version=$v" >"$WORK/app/config.ini"
  docker build -q -t myapp:$v "$WORK" >/dev/null
done
(cd "$WORK" && if [ -n "${DRY:-}" ]; then
  export PATH="$WORK/bin:$PATH"
  s3lo push myapp:1.0 local://./store/myapp:1.0; s3lo push myapp:1.1 local://./store/myapp:1.1
  s3lo cat local://./store/myapp:1.1 /app/config.ini; s3lo list local://./store/; s3lo stats local://./store/
else PATH="$WORK/bin:$PATH" vhs "$OLDPWD/demo.tape"; fi)
[ -n "${DRY:-}" ] || cp "$WORK/demo.gif" docs/assets/demo.gif
