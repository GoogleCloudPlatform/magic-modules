#!/usr/bin/env bash
exec "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/pre-gen-checks.sh" "$@"
