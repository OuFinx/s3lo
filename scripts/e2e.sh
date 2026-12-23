#!/usr/bin/env bash
# End-to-end check of every s3lo command against one real store.
#
#   scripts/e2e.sh local:///tmp/store//                       # plain directory, no S3
#   scripts/e2e.sh s3://my-bucket/ http://127.0.0.1:9000      # any S3-compatible service
#
# Needs docker, jq, crane and cosign. S3LO=<path> picks the binary, PORT the serve port.
# Every check runs even when an earlier one failed; the exit code is the number of failures.
set -uo pipefail

STORE=${1:?store ref, e.g. local://./store/ or s3://bucket/}
ENDPOINT=${2:-}
S3LO=${S3LO:-./s3lo}
PORT=${PORT:-15000}
UPSTREAM=${UPSTREAM:-public.ecr.aws/docker/library/alpine:3.20}
RUN=e2e$$
WORK=$(mktemp -d)
FAILED=0
SERVE_PID=

s3lo() { if [ -n "$ENDPOINT" ]; then "$S3LO" "$@" --endpoint "$ENDPOINT"; else "$S3LO" "$@"; fi; }
cleanup() {
  [ -n "$SERVE_PID" ] && kill "$SERVE_PID" 2>/dev/null
  docker image ls -q --filter "reference=$RUN*" | sort -u | xargs docker rmi -f >/dev/null 2>&1
  rm -r "$WORK"
}
trap cleanup EXIT

# ok NAME CMD... passes when CMD succeeds; no NAME CMD... passes when it fails.
ok() { local n=$1; shift; if "$@" >"$WORK/out" 2>&1; then echo "PASS $n"; else echo "FAIL $n"; tail -3 "$WORK/out" | sed 's/^/     /'; FAILED=$((FAILED + 1)); fi; }
no() { local n=$1; shift; if "$@" >"$WORK/out" 2>&1; then echo "FAIL $n (expected an error)"; tail -3 "$WORK/out" | sed 's/^/     /'; FAILED=$((FAILED + 1)); else echo "PASS $n"; fi; }
eq() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: got '$2', want '$3'"; FAILED=$((FAILED + 1)); fi; }

build() { # tag, version: one ~40 MB layer that differs only in version.txt
  docker build -q -t "$RUN:$1" --build-arg "V=$2" "$WORK/ctx" >/dev/null
}
serve() { # extra flags...
  [ -n "$SERVE_PID" ] && { kill "$SERVE_PID"; wait "$SERVE_PID" 2>/dev/null; }
  if [ -n "$ENDPOINT" ]; then "$S3LO" serve "$STORE" --port "$PORT" "$@" --endpoint "$ENDPOINT" >"$WORK/serve.log" 2>&1 &
  else "$S3LO" serve "$STORE" --port "$PORT" "$@" >"$WORK/serve.log" 2>&1 & fi
  SERVE_PID=$!
  for _ in $(seq 50); do curl -sf "http://127.0.0.1:$PORT/readyz" >/dev/null && return; sleep 0.1; done
  echo "FAIL serve did not become ready"; cat "$WORK/serve.log"; FAILED=$((FAILED + 1))
}

mkdir "$WORK/ctx"
head -c 40000000 /dev/urandom >"$WORK/ctx/blob.bin"
cat >"$WORK/ctx/Dockerfile" <<DOCKER
FROM $UPSTREAM
ARG V
COPY blob.bin /tmp/blob.bin
RUN mkdir /app && cp /tmp/blob.bin /app/a.bin && echo "\$V" > /app/version.txt && ln -s version.txt /app/link.txt && cp /tmp/blob.bin /app/z.bin
CMD ["cat", "/app/version.txt"]
DOCKER
build v1 one; build v2 two

echo "== push / pull"
ok "push" s3lo push "$RUN:v1" "$STORE$RUN/app:v1"
out=$(s3lo push "$RUN:v2" "$STORE$RUN/app:v2" --output json 2>/dev/null)
echo "     $(jq -c '{bytes, bytes_uploaded, chunks, chunks_uploaded}' <<<"$out")"
ok "re-push uploads only part of the image" jq -e '.bytes_uploaded > 0 and .bytes_uploaded < .bytes / 3' <<<"$out"
id=$(docker image inspect -f '{{.Config.Cmd}}{{.RootFS.Layers}}' "$RUN:v2")
docker rmi -f "$RUN:v2" >/dev/null
ok "pull" s3lo pull "$STORE$RUN/app:v2" "$RUN:v2"
eq "pulled image is identical" "$(docker image inspect -f '{{.Config.Cmd}}{{.RootFS.Layers}}' "$RUN:v2")" "$id"
eq "pulled image runs" "$(docker run --rm "$RUN:v2")" two
no "pull of a missing tag fails" s3lo pull "$STORE$RUN/app:nope"

echo "== read"
eq "list" "$(s3lo list "$STORE" --output json | jq -c --arg n "$RUN/app" '.[]|select(.name==$n)|.tags')" '["v1","v2"]'
ok "inspect" s3lo inspect "$STORE$RUN/app:v1"
ok "stats" s3lo stats "$STORE"
ok "stats --layers" s3lo stats "$STORE" --layers
ok "doctor" s3lo doctor "$STORE"
eq "cat" "$(s3lo cat "$STORE$RUN/app:v1" /app/version.txt 2>/dev/null)" one
eq "cat follows a symlink" "$(s3lo cat "$STORE$RUN/app:v2" /app/link.txt 2>/dev/null)" two
no "cat of a missing file fails" s3lo cat "$STORE$RUN/app:v1" /nope

echo "== copy"
ok "copy multi-arch from a registry" s3lo copy "$UPSTREAM" "$STORE$RUN/alpine:3"
ok "copied index keeps every platform" jq -e '.platforms | length > 3' <<<"$(s3lo inspect "$STORE$RUN/alpine:3" --output json)"
ok "pull a copied image" s3lo pull "$STORE$RUN/alpine:3" "$RUN-alpine:3"
eq "copied image runs" "$(docker run --rm "$RUN-alpine:3" echo hi)" hi
eq "cat from a copied image" "$(s3lo cat "$STORE$RUN/alpine:3" /etc/alpine-release 2>/dev/null | cut -d. -f1,2)" 3.20
digest=$(crane digest "$UPSTREAM")
ok "copy by digest" s3lo copy "${UPSTREAM%:*}@$digest" "$STORE$RUN/alpine:pinned"
ok "copy inside the store" s3lo copy "$STORE$RUN/app:v1" "$STORE$RUN/app:v3"
ok "copy out to a directory" s3lo copy "$STORE$RUN/app:v1" "local://$WORK/out-store//app:v1"
eq "read from the directory" "$("$S3LO" cat "local://$WORK/out-store//app:v1" /app/version.txt 2>/dev/null)" one

ok "copy back in from a directory" s3lo copy "local://$WORK/out-store//app:v1" "$STORE$RUN/back:v1"
eq "read what came back" "$(s3lo cat "$STORE$RUN/back:v1" /app/version.txt 2>/dev/null)" one

echo "== sign / verify"
(cd "$WORK" && COSIGN_PASSWORD=x cosign generate-key-pair >/dev/null 2>&1)
export COSIGN_PASSWORD=x
no "verify an unsigned image fails" s3lo verify "$STORE$RUN/app:v1" --key "$WORK/cosign.pub"
ok "sign" s3lo sign "$STORE$RUN/app:v1" --key "$WORK/cosign.key"
ok "verify" s3lo verify "$STORE$RUN/app:v1" --key "$WORK/cosign.pub"
ok "sign multi-arch" s3lo sign "$STORE$RUN/alpine:3" --key "$WORK/cosign.key"

echo "== serve"
serve
R=127.0.0.1:$PORT/$RUN
# crane checks the digest of everything it downloads, so a finished pull is the proof.
ok "crane pulls a chunked image" crane pull --insecure --format=oci "$R/app:v1" "$WORK/oci1"
ok "crane pulls a multi-arch image" crane pull --insecure --format=oci "$R/alpine:3" "$WORK/oci2"
# Digests alone do not prove that a runtime can unpack a layer, so read the files out as well.
ok "served layers unpack" bash -o pipefail -c "crane export --insecure $R/app:v1 - | tar -tf - app/a.bin"
cfg=$(crane manifest --insecure "$R/app:v1" | jq -r '"\(.config.digest) \(.config.size)"')
eq "blob HEAD reports its size" "$(curl -sIL "http://127.0.0.1:$PORT/v2/$RUN/app/blobs/${cfg% *}" | tr -d '\r' | awk 'tolower($1)=="content-length:"{print $2}')" "${cfg#* }"
ok "re-tag onto unsigned names, then serve signed only" s3lo copy "$STORE$RUN/app:v1" "$STORE$RUN/app:moved" --force
serve --verify-key "$WORK/cosign.pub"
no "unsigned image refused" crane manifest --insecure "$R/app:v2"
ok "signed image served" crane pull --insecure --format=oci "$R/app:v1" "$WORK/oci3"
no "signed content under an unsigned tag refused" crane manifest --insecure "$R/app:moved"
ok "signed multi-arch image served" crane pull --insecure --format=oci "$R/alpine:3" "$WORK/oci4"
kill "$SERVE_PID"; wait "$SERVE_PID" 2>/dev/null; SERVE_PID=

echo "== policy / cleanup"
ok "set immutable" s3lo config set "$STORE$RUN/app" immutable=true
no "overwrite of an immutable tag refused" s3lo push "$RUN:v2" "$STORE$RUN/app:v1"
no "delete of an immutable tag refused" s3lo delete "$STORE$RUN/app:v1"
ok "unset immutable, keep one tag" s3lo config set "$STORE$RUN/app" immutable= lifecycle.keep_last=1
ok "clean is a dry run by default" s3lo clean "$STORE"
eq "dry run deleted nothing" "$(s3lo list "$STORE" --output json | jq --arg n "$RUN/app" '.[]|select(.name==$n)|.tags|length')" 4
ok "clean --confirm" s3lo clean "$STORE" --confirm
eq "clean kept the newest tag" "$(s3lo list "$STORE" --output json | jq -c --arg n "$RUN/app" '.[]|select(.name==$n)|.tags')" '["moved"]'
eq "kept tag is still readable" "$(s3lo cat "$STORE$RUN/app:moved" /app/version.txt 2>/dev/null)" one
ok "delete" s3lo delete "$STORE$RUN/app:moved"
no "deleted tag is gone" s3lo inspect "$STORE$RUN/app:moved"
ok "doctor after cleanup" s3lo doctor "$STORE"

echo "== $FAILED failed"
exit "$FAILED"
