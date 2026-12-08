#!/usr/bin/env bash
set -euo pipefail

phase=${1:?missing acceptance phase}

unavailable() {
  echo "::error::Could not read the ephemeral account credentials."
  if [[ "$phase" == inventory ]]; then
    echo "Account inventory unavailable (credentials could not be read)." > "$RUNNER_TEMP/account-inventory.md"
  fi
  exit 1
}

field() {
  jq -er --arg key "$1" '.[$key] | strings | select(length > 0 and (test("[[:cntrl:]]") | not))' <<< "$account" 2>/dev/null
}

account=$(age -d -i "$RUNNER_TEMP/age-key.txt" "$RUNNER_TEMP/artifact/credentials.json.age" 2>/dev/null) || unavailable

if [[ "$phase" == handle ]]; then
  # A cancelled test or invalid API key must not prevent account deletion.
  token=$(field token) || unavailable
  printf '::add-mask::%s\n' "${token//%/%25}"
  printf 'token=%s\n' "$token" >> "$GITHUB_OUTPUT"
  exit 0
fi

REDISCLOUD_URL=$(field cloudUrl) || unavailable
REDISCLOUD_ACCESS_KEY=$(field accessKey) || unavailable
REDISCLOUD_SECRET_KEY=$(field secretKey) || unavailable
unset account
printf '::add-mask::%s\n' "${REDISCLOUD_URL//%/%25}" "${REDISCLOUD_ACCESS_KEY//%/%25}" "${REDISCLOUD_SECRET_KEY//%/%25}"
export REDISCLOUD_URL REDISCLOUD_ACCESS_KEY REDISCLOUD_SECRET_KEY

case "$phase" in
  test) exec make testacc ;;
  sweep) export SWEEP_AGE_THRESHOLD=0s; exec make sweep ;;
  inventory) exec python3 -u scripts/acceptance_account_inventory.py > "$RUNNER_TEMP/account-inventory.md" ;;
  *) echo "Unknown acceptance phase" >&2; exit 2 ;;
esac
