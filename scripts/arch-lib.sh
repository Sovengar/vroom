#!/usr/bin/env bash
# Shared by the Arch-family jobs (cleanroom, cd-infra). Sourced, never executed.
#
# Both need the same two things: a toolchain on the distribution PROD runs, and a
# suite that runs as an ordinary user. Root bypasses the permission checks the tail,
# cli and tui tests build their error branches on, so a green run as root proves
# nothing.

# arch_install <packages...>: a full upgrade first, because the rolling image is older
# than the repos and a partial upgrade breaks pacman.
arch_install() {
	pacman -Syu --noconfirm
	pacman -S --noconfirm --needed "$@"
}

# arch_workdir_as_ci <source-tree>: prints the path of the copy the suite runs in.
# A COPY and not a chown: the source tree is usually a bind mount of the operator's
# own checkout, and its ownership must come out untouched.
arch_workdir_as_ci() {
	local src="$1"
	id -u ci >/dev/null 2>&1 || useradd -m -s /bin/bash ci
	rm -rf /workspace
	cp -a "$src" /workspace
	chown -R ci /workspace
	printf '%s' /workspace
}

# arch_as_ci <command>: runs in the copy as ci. safe.directory, because the copy is
# reached through a path git did not create for this user.
arch_as_ci() {
	su -s /bin/bash ci -c "cd /workspace && git config --global --add safe.directory /workspace && $1"
}

# arch_banner <extra>: one line saying WHICH environment ran, so a red is reproducible.
arch_banner() {
	printf 'env: %s / %s / %s\n' \
		"$(. /etc/os-release && echo "$PRETTY_NAME")" \
		"$(su -s /bin/bash ci -c 'go version')" \
		"${1:-no extra}"
}
