#!/usr/bin/env bash
# Keeps the test accounts on production, by hand, over SSM (terraform output testers_command). Safe to rerun.
#
# The game's admin API is how the accounts get their level and gear, and production keeps it off. So this turns it on
# for the length of one run, on the stack's own network only, runs the testers image against it, and always turns it
# off again: the game restarts twice. If the admin port still answers afterwards, it fails loudly.
set -Eeuo pipefail

HOST_ENV=${HOST_ENV:-/etc/compose-host/host.env}
COMPOSE=${COMPOSE:-finga-compose} # docker compose with the current release's settings and secrets (deploy.sh)

log() { printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*"; }
die() {
	log "error: $*" >&2
	exit 1
}

set -a
# shellcheck source=/dev/null
. "$HOST_ENV"
set +a
: "${AWS_REGION:?}" "${SSM_PREFIX:?}"
cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/../.." # the release's root, where compose-release put infra/

# The deploy's own Compose files, as its settings name them, then the run's.
files=$(
	set -a
	# shellcheck source=/dev/null
	. infra/deploy/prod.env
	printf '%s' "$COMPOSE_FILE"
)
normal=()
for file in ${files//:/ }; do normal+=(-f "$file"); done
compose() { "$COMPOSE" "${normal[@]}" "$@"; }
admin_on() { "$COMPOSE" "${normal[@]}" -f infra/deploy/testers-admin.yml "$@"; }

FINGA_PASSWORD=$(aws ssm get-parameter --region "$AWS_REGION" --name "$SSM_PREFIX/env/FINGA_TESTERS_PASSWORD" \
	--with-decryption --query Parameter.Value --output text)
[[ -n $FINGA_PASSWORD && $FINGA_PASSWORD != None ]] || die "no $SSM_PREFIX/env/FINGA_TESTERS_PASSWORD: apply Terraform first"
export FINGA_PASSWORD

# Waits for the game's /readyz on its published ops port: its container has no health check for compose to wait on.
wait_ready() {
	local url=http://127.0.0.1:${FINGA_OPS_PORT:-9100}/readyz deadline=$((SECONDS + ${DEPLOY_HEALTH_TIMEOUT:-300}))
	until curl -fsS --max-time 5 -o /dev/null "$url"; do
		if ((SECONDS >= deadline)); then
			log "no 2xx from $url after ${DEPLOY_HEALTH_TIMEOUT:-300}s" >&2
			return 1
		fi
		sleep 2
	done
}

# The game as the deploy has it, then proof that nothing answers on the admin port from inside the network.
restore() {
	local status=$?
	trap - EXIT ERR
	log "restoring the game with its admin API off"
	if ! { compose up -d --no-build --pull never --no-deps finga && wait_ready; }; then
		log "FAILED to restore finga: its admin API may still be on; run compose-release on the current release" >&2
		exit 1
	fi
	local answered=0
	compose exec -T web sh -c 'nc -z -w 3 finga 9200' || answered=$?
	case $answered in
	0)
		log "FAILED: finga:9200 still answers after the restore; run compose-release on the current release" >&2
		exit 1
		;;
	1) log "finga:9200 refuses, as it should" ;;
	*)
		log "FAILED to check finga:9200 (exit $answered); its admin API may still be on" >&2
		exit 1
		;;
	esac
	exit "$status"
}
trap restore EXIT

if [[ ${REGISTRY:-} == *.dkr.ecr.*.amazonaws.com ]]; then
	aws ecr get-login-password --region "$AWS_REGION" |
		docker login --username AWS --password-stdin "$REGISTRY" >/dev/null 2>&1
fi
compose pull --quiet testers

log "starting finga with its admin API on, reachable from the stack's network only"
admin_on up -d --no-build --pull never --no-deps finga
wait_ready
log "keeping the test accounts"
admin_on run --rm --no-deps -e FINGA_PASSWORD -e FINGA_SERVER=http://finga:8080 -e FINGA_ADMIN=http://finga:9200 testers
