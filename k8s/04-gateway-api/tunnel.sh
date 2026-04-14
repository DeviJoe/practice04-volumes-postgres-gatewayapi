#!/usr/bin/env bash

set -euo pipefail

MINIKUBE_PROFILE="${MINIKUBE_PROFILE:-csf-cluster}"

exec sudo minikube -p "${MINIKUBE_PROFILE}" tunnel --bind-address 127.0.0.1
