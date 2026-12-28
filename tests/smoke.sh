#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
image=${1:-exporter:test}
tmp=$(mktemp -d)
network="exporter-test-$$"
mock="$network-api"
app="$network-app"
cleanup() {
  docker rm -f "$app" "$mock" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
docker network create "$network" >/dev/null
cp mock.py "$tmp/"
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$tmp/key.pem" -out "$tmp/cert.pem" \
  -subj /CN=backboard.railway.com -addext subjectAltName=DNS:backboard.railway.com -days 1 2>/dev/null
chmod 644 "$tmp/cert.pem"
docker run -d --name "$mock" --network "$network" --network-alias backboard.railway.com \
  -v "$tmp:/mock:ro" -w /mock python:3.15-alpine python mock.py
[[ $(docker image inspect -f '{{.Config.User}}' "$image") == 65532:65532 ]]
if docker run --rm --network none "$image" >"$tmp/error" 2>&1; then exit 1; fi
grep -q RAILWAY_API_KEY "$tmp/error"

for cache in true false; do
  port=9090
  extra=()
  if [[ $cache == false ]]; then port=9191; extra=(-e PORT=9191); fi
  docker run -d --name "$app" --network "$network" --read-only --health-interval=1s \
    --health-start-interval=1s -p "127.0.0.1::$port" "${extra[@]}" \
    -v "$tmp/cert.pem:/mock.pem:ro" -e SSL_CERT_FILE=/mock.pem \
    -e NO_PROXY=backboard.railway.com -e no_proxy=backboard.railway.com \
    -e ENABLE_CACHE="$cache" -e MAX_RETRIES=0 -e RAILWAY_API_KEY=smoke-token \
    -e ENVIRONMENT_TARGETS=p:e,q:f,p:bad "$image"
  for _ in {1..30}; do
    if [[ $(docker inspect -f '{{.State.Health.Status}}' "$app") == healthy ]]; then break; fi
    sleep 1
  done
  [[ $(docker inspect -f '{{.State.Health.Status}}' "$app") == healthy ]]
  url="http://$(docker port "$app" "$port/tcp")"
  [[ $(curl -fsS "$url/health") == OK ]]
  curl -fsS "$url/" > "$tmp/index"
  python3 -c 'import sys,json; c=json.load(sys.stdin)["config"]; assert c["target_count"]==3 and c["cache_enabled"]==json.loads(sys.argv[1])' "$cache" < "$tmp/index"
  for _ in 1 2; do
    curl -fsS --max-time 15 "$url/metrics" > "$tmp/metrics"
    grep -E '^# (HELP|TYPE) railway_service_|^railway_service_.*environment_id="e"' "$tmp/metrics" > "$tmp/services"
    diff -u testdata/services.prom "$tmp/services"
    # Both services in the second project have zero CPU limits and no memory data.
    [[ $(grep -c '^railway_service_' "$tmp/metrics") == 12 ]]
    for id in a b; do
      grep -Fq "railway_service_cpu_usage{environment_id=\"f\",environment_name=\"prod\",project_name=\"other\",service_id=\"$id\",service_name=\"$id\"} 1" "$tmp/metrics"
    done
    # Preserve the existing _gb API. Fail on any new lint or parse error.
    if command -v promtool >/dev/null; then
      if ! promtool check metrics < "$tmp/services" > "$tmp/lint" 2>&1; then
        diff -u testdata/promtool.txt "$tmp/lint"
      fi
    fi
  done
  docker stop "$app" >/dev/null
  [[ $(docker wait "$app") == 0 ]]
  docker logs "$app" > "$tmp/logs" 2>&1
  grep -q 'Server stopped gracefully' "$tmp/logs"
  if grep -q smoke-token "$tmp/logs" "$tmp/index" "$tmp/metrics"; then exit 1; fi
  docker rm "$app" >/dev/null
  echo "Passed with cache=$cache on port $port"
done
