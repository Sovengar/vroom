.PHONY: all build install uninstall init test test-integration fmt-check lint check run clean mutate mutate-diff coverage coverage-check smoke pre-push hooks watch-ci vuln

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.Version=$(VERSION)"
INSTALL_DIR := $(HOME)/.local/bin
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION := v1.10.0
MUTATE_BASE ?= main

all: build test

# Mutation gate scope, read by scripts/mutate.sh (a second hardcoded copy is one more
# thing that can drift from what `make mutate` actually runs). The alternation MUST stay
# quoted where it expands: unquoted, sh reads each '|' as a pipe.
MUTATE_EXCLUDE ?= (\.worktrees/|internal/testutil/)

# El sello de procedencia se exige, no se supone. Medido en este repo:
#   - compilando desde el checkout principal, Go estampa vcs.revision con el
#     default (auto), sin necesidad de -buildvcs;
#   - compilando desde un worktree ENLAZADO, Go NO estampa nada y no falla: el
#     binario sale sin procedencia y sin error.
# Un binario sin sello es indistinguible de uno viejo, y quien ejecuta
# ~/.local/bin/vroom no tiene forma de saber que revision esta probando.
#
# The artifact goes to bin/vroom, the repo-local, gitignored path that CI builds,
# smokes and uploads; install only copies that file.
# Toolchain: every Go invocation below runs through the project one, resolved by
# "mise which go", which honours this directory's .mise.toml even when mise's shims
# are not first in PATH (this machine puts the static installs/ dirs in front of
# them). GOROOT is cleared because a stale one can disagree with the binary.
# Override with: make GO=/path/to/go
GO_BIN ?= $(shell mise which go 2>/dev/null || command -v go)
GO     ?= env -u GOROOT $(GO_BIN)

# Formatting only: no network, no typecheck, no module download. Answers in about a
# second, which is why it runs FIRST in check, pre-push and CI: a formatting break
# gets named before the linter's slower failure, and a linter or network break cannot
# hide it. Untracked and tracked files both, minus what .gitignore excludes
# (.worktrees/ included).
# Formatting only: no network, no typecheck. The logic lives in scripts/fmt-check.sh so
# that check, pre-push and CI run the same code and no copy can drift.
fmt-check:
	@scripts/fmt-check.sh

build:
	$(GO) build -buildvcs=true $(LDFLAGS) -o bin/vroom ./cmd/vroom
	@echo "built bin/vroom ($(VERSION))"

# El binario desplegado se verifica contra el HEAD desde el que se compilo. No
# se exige compilar desde el checkout principal: un binario con el sello del
# commit que se acaba de compilar es correcto dondequiera que se compilo. Lo que
# no es admisible es un binario sin sello, o con un sello que no sea el de esta
# compilacion. Asi fue como se desplego una revision vieja sin que nadie lo
# notara: el deploy corrio contra un arbol que aun no era el que se iba a
# mergear, y no habia nada que lo dijera.
install: build
	@install -d $(INSTALL_DIR)
	@install -m 0755 bin/vroom $(INSTALL_DIR)/vroom.tmp && mv -f $(INSTALL_DIR)/vroom.tmp $(INSTALL_DIR)/vroom
	@want=$$(git rev-parse HEAD); \
	 got=$$(go version -m $(INSTALL_DIR)/vroom 2>/dev/null | sed -n 's/.*vcs\.revision=//p'); \
	 if [ "$$got" != "$$want" ]; then \
	   echo "install: ABORTADO — el binario no lleva la revision recien compilada." >&2; \
	   echo "  revision compilada: $$want" >&2; \
	   echo "  revision estampada: ${got:-<ninguna: el binario no fue compilado con -buildvcs=true>}" >&2; \
	   echo "  Sin sello, esto es indistinguible de un binario viejo. No se deploya." >&2; \
	   exit 1; \
	 fi; \
	 mod=$$(go version -m $(INSTALL_DIR)/vroom 2>/dev/null | sed -n 's/.*vcs\.modified=//p'); \
	 echo "install: $(INSTALL_DIR)/vroom -> $$want${mod:+ (arbol modificado: $$mod)}"

uninstall:
	@rm -f $(INSTALL_DIR)/vroom
	@echo "uninstall: removed $(INSTALL_DIR)/vroom"

run:
	$(GO) run ./cmd/vroom

test:
	$(GO) test -race -count=1 -cover ./...

# The real-infra half, in one place: the tagged e2e suite AND the portless package's
# real integration tests. Both need a live proxy and a portless binary, so both belong
# to CD (scripts/cd-infra.sh) and neither is part of make test.
#
# VROOM_PORTLESS_INTEGRATION is what un-skips internal/portless/integration_test.go:
# without it those three tests are green-by-skip everywhere, which is how they died
# once already.
# build only when no promoted artifact was supplied: with VROOM_BIN set, THAT file is
# the thing under test, and rebuilding first would replace it with a local binary
# before the suite ever execs it.
test-integration: $(if $(VROOM_BIN),,build)
	VROOM_E2E=1 \
	VROOM_PORTLESS_INTEGRATION=1 VROOM_PORTLESS_INTEGRATION_STRICT=1 \
	$(GO) test -tags=integration -count=1 -race ./internal/e2e/... ./internal/portless/

lint:
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run

# Dependency vulnerability scan, pinned like the linter. CI runs it as part of Lint;
# it is deliberately NOT part of `check`: it needs the network and the vuln database.
vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

# Acceptance stage on the built artifact. Never compiles anything itself.
smoke: build
	@scripts/smoke.sh bin/vroom

# One-shot local gate: build + lint + the whole suite + acceptance smoke.
check: fmt-check build lint test smoke
	$(GO) build ./...

# The local mirror of the CI commit stage, meant to run BEFORE the push leaves.
#
# Same stages, same order as .github/workflows/ci.yml: build the artifact, lint, run
# the whole suite ONCE with the race detector and an atomic coverage profile (so
# there is no second test run for coverage), smoke the built binary, then gate the
# diff coverage. If this is green locally, the push should be green; a red one is
# cheaper here than in CI and never reaches main.
#
# Deliberately NOT included: `mutate` (25m in CI, run it manually with
# `make mutate-diff` when the change touches logic worth attacking) and `vuln`
# (network + the whole database).
pre-push:
	@echo "==> fmt-check"
	@scripts/fmt-check.sh
	@echo "==> build"
	$(GO) build -buildvcs=true $(LDFLAGS) -o bin/vroom ./cmd/vroom
	$(GO) build ./...
	@echo "==> lint"
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run
	@echo "==> test (race + coverage profile)"
	$(GO) test -race -count=1 -covermode=atomic -coverprofile=$(COVER_PROFILE) ./...
	@echo "==> acceptance smoke"
	@scripts/smoke.sh bin/vroom
	@echo "==> coverage gate"
	@scripts/diff-coverage.sh "$(COVER_PROFILE)" "$(MUTATE_BASE)"
	@echo "pre-push green: commit stage + acceptance + coverage"

# One idempotent setup for a fresh clone: hook wiring plus the tool check. The
# logic lives in scripts/init.sh, never in the Makefile.
init:
	@scripts/init.sh

# Versioned hooks, installed per clone. `but commit` does not fire pre-commit and
# `jj git push` fires neither: CI stays the authority either way.
hooks:
	git config core.hooksPath .githooks
	@echo "hooks: core.hooksPath=.githooks"

mutate:
	@scripts/mutate.sh --run

mutate-diff:
	@scripts/mutate.sh --diff

COVER_PROFILE ?= coverage.out

coverage: ## Coverage profile of the whole suite
	@$(GO) test -count=1 -covermode=atomic -coverprofile=$(COVER_PROFILE) ./... > /dev/null
	@echo "profile: $(COVER_PROFILE)"

coverage-check: coverage ## Gate: this change's DIFF at 100% (the total is printed, never enforced)
	@scripts/diff-coverage.sh "$(COVER_PROFILE)" "$(MUTATE_BASE)"

# Block until the CI verdict of the current branch (or a given PR) is known:
# 0 green, 1 red, 2 could not watch. Meant to run as a background job.
watch-ci:
	@scripts/watch-ci.sh $(ARGS)

clean:
	rm -rf bin/
