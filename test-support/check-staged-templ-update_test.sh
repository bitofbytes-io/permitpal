#!/usr/bin/env bash
# Exercises the staged templ-update allowlist against a malicious rename and
# against non-regular index modes.

set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
checker="${root}/test-support/check-staged-templ-update.sh"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

cd "${work}"
git init -q
git config user.email "templ-update-check@example.com"
git config user.name "templ-update-check"
mkdir -p .github/workflows
printf 'name: CI\n' > .github/workflows/ci.yml
printf 'module example\n\ngo 1.26.10\n' > go.mod
git add .
git commit -q -m init

expect_reject() {
  local name="$1"
  if bash "${checker}"; then
    echo "expected rejection: ${name}" >&2
    exit 1
  fi
  git reset -q --hard
  git clean -q -fd
}

expect_allow() {
  local name="$1"
  if ! bash "${checker}"; then
    echo "expected allow: ${name}" >&2
    exit 1
  fi
  git reset -q --hard
  git clean -q -fd
}

# git apply --numstat reports only the allowed destination of this rename.
git mv .github/workflows/ci.yml go.sum
git diff --cached --binary > "${work}/rename.patch"
git reset -q --hard
git apply --index --binary "${work}/rename.patch"
expect_reject "rename .github/workflows/ci.yml to go.sum"

ln -sfn /tmp go.mod
git add -- go.mod
expect_reject "replace go.mod with a symlink"

ln -sfn /tmp go.sum
git add -- go.sum
expect_reject "add symlink named go.sum"

git update-index --add --cacheinfo "160000,$(git rev-parse HEAD),go.mod"
expect_reject "replace go.mod with a gitlink"

printf 'sum v1\n' > go.sum
mkdir -p internal/ui
printf 'package ui\n' > internal/ui/login_templ.go
git add -- go.sum internal/ui/login_templ.go
expect_reject "generated templ output alongside go.sum"

printf 'module example\n\ngo 1.27.5\n' > go.mod
printf 'sum v1\n' > go.sum
git add -- go.mod go.sum
expect_allow "regular go.mod modification and go.sum addition"

echo "staged templ update allowlist passed"
