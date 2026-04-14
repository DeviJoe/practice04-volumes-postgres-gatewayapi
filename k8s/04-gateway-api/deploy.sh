#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

MINIKUBE_PROFILE="${MINIKUBE_PROFILE:-csf-cluster}"
ENVOY_GATEWAY_VERSION="${ENVOY_GATEWAY_VERSION:-v1.7.0}"

require_bin() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "missing required command: $1" >&2
    exit 1
  fi
}

require_bin minikube
require_bin kubectl
require_bin helm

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

echo "Checking minikube profile ${MINIKUBE_PROFILE}..."
minikube -p "${MINIKUBE_PROFILE}" status >/dev/null

if ! helm status eg -n envoy-gateway-system >/dev/null 2>&1; then
  echo "Installing Envoy Gateway ${ENVOY_GATEWAY_VERSION}..."
  helm install eg oci://docker.io/envoyproxy/gateway-helm \
    --version "${ENVOY_GATEWAY_VERSION}" \
    -n envoy-gateway-system \
    --create-namespace \
    --wait
else
  echo "Envoy Gateway is already installed, skipping helm install."
fi

echo "Waiting for Envoy Gateway controller..."
kubectl wait \
  --timeout=5m \
  -n envoy-gateway-system \
  deployment/envoy-gateway \
  --for=condition=Available

echo "Checking that notes-app service already exists..."
kubectl get service notes-app -n notes-app >/dev/null

echo "Applying Gateway API resources only..."
kubectl apply -k "${SCRIPT_DIR}"

echo "Waiting for Gateway and HTTPRoute to be ready..."
wait_for_jsonpath \
  "Gateway programmed" \
  "kubectl get gateway notes-gateway -n notes-app -o jsonpath='{.status.conditions[?(@.type==\"Programmed\")].status}'" \
  "True"
wait_for_jsonpath \
  "HTTPRoute accepted" \
  "kubectl get httproute notes-app -n notes-app -o jsonpath='{.status.parents[0].conditions[?(@.type==\"Accepted\")].status}'" \
  "True"

echo
echo "Deployment completed."
echo "Next steps:"
echo "1. Keep a separate terminal open with: sudo minikube -p ${MINIKUBE_PROFILE} tunnel --bind-address 127.0.0.1"
echo "2. Run: ${SCRIPT_DIR}/print-access.sh"
