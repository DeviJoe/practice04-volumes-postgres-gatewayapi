#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

wait_for_jsonpath() {
  local description="$1"
  local cmd="$2"
  local expected="$3"
  local attempts="${4:-60}"
  local sleep_seconds="${5:-5}"
  local value=""

  for ((i = 1; i <= attempts; i++)); do
    value="$(eval "$cmd" 2>/dev/null || true)"
    if [[ "${value}" == "${expected}" ]]; then
      echo "${description}: ${value}"
      return 0
    fi
    sleep "${sleep_seconds}"
  done

  echo "Timed out waiting for ${description}. Last value: ${value:-<empty>}" >&2
  return 1
}

echo "Checking that base Gateway API is already installed..."
kubectl get gatewayclass eg >/dev/null
kubectl get gateway notes-gateway -n notes-app >/dev/null
kubectl get httproute notes-app -n notes-app >/dev/null

echo "Checking that TLS secret already exists..."
kubectl get secret notes-gateway-tls -n notes-app >/dev/null

echo "Applying Gateway API TLS overlay..."
kubectl apply -k "${SCRIPT_DIR}"

echo "Waiting for Gateway and HTTPRoutes to be ready..."
wait_for_jsonpath \
  "Gateway programmed" \
  "kubectl get gateway notes-gateway -n notes-app -o jsonpath='{.status.conditions[?(@.type==\"Programmed\")].status}'" \
  "True"
wait_for_jsonpath \
  "HTTPS HTTPRoute accepted" \
  "kubectl get httproute notes-app -n notes-app -o jsonpath='{.status.parents[0].conditions[?(@.type==\"Accepted\")].status}'" \
  "True"
wait_for_jsonpath \
  "HTTP redirect route accepted" \
  "kubectl get httproute notes-app-http-redirect -n notes-app -o jsonpath='{.status.parents[0].conditions[?(@.type==\"Accepted\")].status}'" \
  "True"

echo
echo "TLS overlay applied."
echo "Run: ${SCRIPT_DIR}/print-access.sh"
