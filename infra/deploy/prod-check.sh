#!/usr/bin/env bash
# Renders production's Compose config as deploy.sh does, from prod.env with stand-ins for what the host and SSM supply,
# and fails if production could keep a development default: the admin API on or reachable (it writes as any session's
# account), Grafana open to anyone or with a known password, or the database behind the committed password. CI runs it.
set -euo pipefail
cd "$(dirname "$0")/../.." # the release's root, where prod.env's paths start
set -a
# shellcheck source=/dev/null # prod.env is plain assignments; its variables are Compose's
. infra/deploy/prod.env
export REGISTRY=registry.invalid IMAGE_TAG=check DEPLOY_SHARED_DIR=/nonexistent FINGA_POSTGRES_PASSWORD=check FINGA_GRAFANA_PASSWORD=check
set +a
problems=$(docker compose --profile obs config --format json | jq -r '
  (if .services.finga.environment.FINGA_ADMIN_ENABLED != "false" then "finga: FINGA_ADMIN_ENABLED is not \"false\"" else empty end),
  (if .services.finga.network_mode == "host" then "finga: on the host network" else empty end),
  (if (.services.finga.environment // {}) | has("CONFIG_PATH") then "finga: CONFIG_PATH names another config" else empty end),
  (.services.finga.volumes[]? | select(.target | startswith("/app/config")) | "finga: \(.source // "a volume") is mounted at \(.target)"),
  (.services | to_entries[] | select(any(.value.ports[]?; .target == 9200 or (.published | tostring) == "9200")) | "\(.key): publishes 9200"),
  (.services.grafana.environment // {} | (
    (if .GF_AUTH_ANONYMOUS_ENABLED != "false" then "grafana: anonymous access is not \"false\"" else empty end),
    (if .GF_AUTH_DISABLE_LOGIN_FORM == "true" then "grafana: the login form is off" else empty end),
    (if (.GF_SECURITY_ADMIN_PASSWORD // "admin") | IN("admin", "grafana", "finga", "") then "grafana: the admin password is a default" else empty end))),
  (.services.postgres.environment.POSTGRES_PASSWORD // "finga" | select(. == "finga") | "postgres: the password is the committed default"),
  (.services | to_entries[] | .key as $k | (.value.environment.FINGA_DATABASE_URL // empty) | select(test("://finga:finga@")) | "\($k): the database URL has the committed password")')
if [[ -n $problems ]]; then
	printf "production's Compose config keeps a development default:\n%s\n" "$problems" >&2
	exit 1
fi
echo "production keeps the admin API off, Grafana closed and the passwords its own"
