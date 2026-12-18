#!/usr/bin/env bash
# Runs testers.sh against a stand-in for finga-compose, aws and docker, and checks that every way a run can end brings
# the game back with its admin API off, and fails loudly when it can't prove it. CI runs it.
set -Eeuo pipefail

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/infra/deploy" "$work/bin"
cp "$here/testers.sh" "$here/testers-admin.yml" "$work/infra/deploy/"
printf 'COMPOSE_FILE=infra/docker-compose.yml:infra/deploy/compose.prod.yml\n' >"$work/infra/deploy/prod.env"
printf "AWS_REGION='ap-southeast-1'\nSSM_PREFIX='/finga/prod'\nREGISTRY='registry.invalid'\n" >"$work/host.env"

# The stand-ins log what they are asked (the game's /readyz only when it answers); the STUB_* variables set how each step ends.
cat >"$work/bin/aws" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "${STUB_PASSWORD-s3cret}"
STUB
cat >"$work/bin/finga-compose" <<'STUB'
#!/usr/bin/env bash
admin=off
for arg in "$@"; do [[ $arg == *testers-admin.yml ]] && admin=on; done
case " $* " in
*" run "*) step=run rc=${STUB_RUN_RC:-0} ;;
*" exec "*) step=probe rc=${STUB_PROBE_RC:-1} ;;
*" up "*) step=up-$admin rc=0; [[ $admin == off ]] && rc=${STUB_RESTORE_RC:-0} ;;
*) step=other rc=0 ;;
esac
echo "$step" >>"$STUB_LOG"
exit "$rc"
STUB
cat >"$work/bin/curl" <<'STUB'
#!/usr/bin/env bash
case " $* " in
*" http://127.0.0.1:9100/readyz "*)
	[[ ${STUB_READY_RC:-0} == 0 ]] && echo ready >>"$STUB_LOG"
	exit "${STUB_READY_RC:-0}"
	;;
*) exit 7 ;;
esac
STUB
printf '#!/usr/bin/env bash\ncat >/dev/null\n' >"$work/bin/docker"
chmod +x "$work/bin/"*

failed=0
# expect <name> <exit code> <steps the stack saw, in order>; the environment sets the stand-ins' endings.
expect() {
	local name=$1 want_rc=$2 want_steps=$3 rc=0 steps
	: >"$work/log"
	PATH="$work/bin:$PATH" HOST_ENV="$work/host.env" STUB_LOG="$work/log" bash "$work/infra/deploy/testers.sh" \
		>"$work/out" 2>&1 || rc=$?
	steps=$(paste -sd' ' "$work/log")
	if [[ $rc != "$want_rc" || $steps != "$want_steps" ]]; then
		printf 'FAIL %s: exit %s, steps "%s"; want exit %s, steps "%s"\n' "$name" "$rc" "$steps" "$want_rc" "$want_steps" >&2
		sed 's/^/    /' "$work/out" >&2
		failed=1
	else
		printf 'ok   %s\n' "$name"
	fi
}

export COMPOSE=finga-compose DEPLOY_HEALTH_TIMEOUT=1
expect "a run brings the game back and proves the port closed" 0 "other up-on ready run up-off ready probe"
STUB_RUN_RC=3 expect "a failed run still restores, and keeps its exit code" 3 "other up-on ready run up-off ready probe"
STUB_PROBE_RC=0 expect "an admin port that still answers fails" 1 "other up-on ready run up-off ready probe"
STUB_PROBE_RC=127 expect "a probe that can't tell fails" 1 "other up-on ready run up-off ready probe"
STUB_RESTORE_RC=1 expect "a restore that fails, fails" 1 "other up-on ready run up-off"
STUB_READY_RC=1 expect "a game that never answers /readyz fails, and is restored" 1 "other up-on up-off"
STUB_PASSWORD=None expect "no password in SSM stops before the game is touched" 1 ""
exit "$failed"
