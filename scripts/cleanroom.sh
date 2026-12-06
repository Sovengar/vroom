#!/usr/bin/env bash
# The suite on the distribution PROD runs on (Arch family), with nothing from the
# operator's home: no dotfiles, no global git config, no aliases, no services on a
# familiar port. CI runs it inside archlinux:latest; locally it is the same command:
#
#   docker run --rm -v "$PWD:/src" -w /src archlinux:latest bash scripts/cleanroom.sh
#
# What it catches that the suite on a hosted runner cannot: a test that only passes
# because the developer's global config or a listener already on the host made it so
# (merge.ff=only, a busy 8080 and an overlayfs whose directory size is 0 are the three
# measured cases).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=scripts/arch-lib.sh
. "$here/arch-lib.sh"

if [ "$(id -u)" -ne 0 ]; then
	# Already an ordinary user on a real Arch host: the toolchain is theirs and the
	# suite runs in place.
	echo "cleanroom: not root, running the suite in place with the local toolchain"
	make test
	exit 0
fi

arch_install git go gcc make fd
arch_workdir_as_ci "$PWD" >/dev/null
arch_banner "no portless"

# The same entry point a developer types: green here means green on a clean Arch.
arch_as_ci "make test"
