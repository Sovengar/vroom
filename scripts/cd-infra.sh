#!/usr/bin/env bash
# The CD gate: the built artifact against REAL infrastructure -- a real portless proxy,
# a real route, a real HTTP answer -- on the distribution PROD runs on.
#
# Not part of CI and not part of make test: the tests carry the integration build tag,
# so the hermetic suite never compiles them, and this script is only called by the CD
# pipeline (release.yml). Locally it is the same command as cleanroom:
#
#   docker run --rm -v "$PWD:/src" -w /src archlinux:latest bash scripts/cd-infra.sh
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=scripts/arch-lib.sh
. "$here/arch-lib.sh"

# Pinned exactly like the CI Integration job: an upgrade would turn a MEASURED fact
# into an unmeasured one.
PORTLESS_VERSION="0.15.6"

if [ "$(id -u)" -ne 0 ]; then
	echo "cd-infra: needs a container it can provision (see the header)" >&2
	exit 1
fi

# python: the fixture app. nodejs+npm: portless is an npm package. fd: scanner parity.
# jq: scripts/smoke.sh parses the CLI's JSON with it.
arch_install git go gcc make fd jq python nodejs npm

npm install -g "portless@${PORTLESS_VERSION}"
got="$(portless --version)"
if [ "$got" != "${PORTLESS_VERSION}" ]; then
	echo "cd-infra: expected portless ${PORTLESS_VERSION}, got ${got}" >&2
	exit 1
fi

arch_workdir_as_ci "$PWD" >/dev/null
arch_banner "portless ${got}"

# The artifact the release publishes, built once: the same file is what the
# integration tests exec and what a human can then poke by hand.
arch_as_ci "make build"

# The acceptance stage, moved here from CI: it drives the real binary, so it is not a
# unit test. Seconds, and it walks the CLI contract both ways before anything is
# published.
arch_as_ci "scripts/smoke.sh bin/vroom"

# STRICT: a skipped real-infra test in CD is a red. A green job that skipped every
# test it exists for would be worse than a failing one.
arch_as_ci "VROOM_E2E=1 VROOM_E2E_STRICT=1 make test-integration"
