#!/usr/bin/env bash

set -euo pipefail

HOSTNAME="${NOTES_HOSTNAME:-notes.csf.test}"
ADDRESS="$(kubectl get gateway notes-gateway -n notes-app -o jsonpath='{.status.addresses[0].value}' 2>/dev/null || true)"

if [[ -z "${ADDRESS}" ]]; then
  echo "Gateway address is empty."
  echo "Start 'minikube tunnel' in another terminal and wait until the Gateway gets an address."
  exit 1
fi

echo "Gateway address: ${ADDRESS}"
echo "Add this line to /etc/hosts:"
echo "${ADDRESS} ${HOSTNAME}"
echo
echo "Quick checks:"
echo "curl -k -H 'Host: ${HOSTNAME}' https://${ADDRESS}/healthz"
echo "Open in browser: https://${HOSTNAME}"
