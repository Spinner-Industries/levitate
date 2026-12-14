#!/usr/bin/env bash
# Starts the local stack (docker-compose.yml beside this script, #3186) and
# checks that the API and the web app serve the test set, then stops it.
# Run from anywhere; COMPOSE_FILE, if set, is read relative to this directory.
# Used by .github/workflows/local-stack.yml and by the export's checks.
set -euo pipefail
cd "$(dirname "$0")"

stop() {
  status=$?
  if [ "$status" -ne 0 ]; then
    docker compose logs --no-color || true
  fi
  docker compose down --volumes || true
  exit "$status"
}
trap stop EXIT

# `up` waits for each depends_on condition, so it returns once the test set is
# loaded, the API is healthy and the web app has started.
docker compose up --build --detach

for _ in $(seq 30); do
  curl -fsS -o /dev/null http://localhost:3000/sign-in && break
  sleep 2
done
curl -fsS http://localhost:8080/levitate/health
# The test set's movements, from the API and through the web app's proxy.
curl -fsS http://localhost:8080/levitate/v1/movements/catalog | grep -q 'Hip Hinge'
curl -fsS http://localhost:3000/api/movements/catalog | grep -q 'Hip Hinge'
curl -fsSL -o /dev/null http://localhost:3000/
curl -fsS http://localhost:3000/sign-in | grep -q 'local stub'
# The sign-in stub: the web route exchanges the fixture token for a session.
# It accepts only a same-origin POST, so send the Origin a browser would.
curl -fsS -i -X POST http://localhost:3000/api/auth/apple \
  -H 'Origin: http://localhost:3000' \
  -H 'Content-Type: application/json' \
  -d '{"id_token":"local-apple-sdk-fixture-token","authorization_code":"local"}' \
  | grep -qi '^set-cookie: levitate_session='
echo "local stack serves the test set"
