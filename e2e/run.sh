#!/usr/bin/env bash
# Builds and starts the e2e Jenkins, runs the tests against it and tears it down.
# Usage: e2e/run.sh [jenkins-image-tag]   (default: lts-jdk17). Requires docker and go.
set -euo pipefail

cd "$(dirname "$0")/.."
tag="${1:-lts-jdk17}"
name="gojenkins-e2e"
export JENKINS_URL="${JENKINS_URL:-http://localhost:8080}"
export JENKINS_USER="${JENKINS_USER:-admin}"
export JENKINS_PASSWORD="${JENKINS_PASSWORD:-admin}"

docker build -t "$name:$tag" --build-arg "JENKINS_TAG=$tag" e2e/jenkins
docker rm -f "$name" >/dev/null 2>&1 || true
docker run -d --restart always --name "$name" -p 8080:8080 "$name:$tag" >/dev/null
trap 'docker logs "$name" >e2e/jenkins.log 2>&1 || true; docker rm -f "$name" >/dev/null 2>&1 || true' EXIT

echo "waiting for Jenkins..."
for _ in $(seq 1 90); do
  if curl -fsS -u "$JENKINS_USER:$JENKINS_PASSWORD" "$JENKINS_URL/api/json" >/dev/null 2>&1; then ready=1; break; fi
  sleep 2
done
[ "${ready:-0}" = 1 ] || { echo "Jenkins did not become ready"; docker logs "$name" | tail -50; exit 1; }

go test -tags e2e -count=1 -v -timeout 15m ./e2e/...
