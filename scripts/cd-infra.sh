#!/usr/bin/env bash
# The CD gate: the built artifact against REAL infrastructure -- a real portless proxy,
# a real route, a real HTTP answer -- on the distribution PROD runs on.
#
# Not part of CI and not part of make test: the tests carry the integration build tag,
# so the hermetic suite never compiles them, and this script is only called by the CD
# pipeline (release.yml). Run it locally with:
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

# The bytes under test are the bytes the release publishes. VROOM_BIN is set by the
# pipeline to the artifact CI already built and stamped; building here would test a
# different binary (different toolchain, different libc) and prove nothing about what
# ships. Locally, with no artifact at hand, the build is the fallback.
bin="/workspace/bin/vroom"
if [ -n "${VROOM_BIN:-}" ]; then
	# bin/ is gitignored, so a fresh CI checkout has no directory to copy into.
	mkdir -p "${bin%/*}"
	cp "${VROOM_BIN}" "$bin"
	# upload-artifact does not preserve modes: every downloaded file is 0644.
	chmod 0755 "$bin"
	chown ci "$bin"
	echo "cd-infra: testing the promoted artifact (${VROOM_BIN})"
else
	echo "cd-infra: no promoted artifact, building the binary here"
	arch_as_ci "make build"
fi

# The whole suite, no -short: CI runs units only, so this is the only place the
# process, startsvc and orchestrate tests actually run.
arch_as_ci "make test"

# The acceptance stage, moved here from CI: it drives the real binary, so it is not a
# unit test. Seconds, and it walks the CLI contract both ways before anything is
# published.
arch_as_ci "scripts/smoke.sh bin/vroom"

# Both real-infra lanes behind one target: a skipped real-infra test in CD is a red,
# because a green run that skipped everything it exists for proves nothing.
arch_as_ci "VROOM_BIN='$bin' make test-integration"
