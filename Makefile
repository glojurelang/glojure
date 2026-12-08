R := https://github.com/makeplus/makes
M := .cache/makes
$(shell [ -d '$M' ] || git clone -q $R '$M')

include $M/init.mk

GO-VERSION ?= 1.24.0
CLOJURE-STDLIB-SOURCE-VERSION ?= 1.12.4

include $M/go.mk
include $M/gloat.mk
include $M/perl.mk
include $M/babashka.mk
include $M/gh.mk
include $M/clean.mk
include $M/yamlscript.mk
include $M/shell.mk

CLOJURE-STDLIB-VERSION := clojure-$(CLOJURE-STDLIB-SOURCE-VERSION)
STDLIB-ORIGINALS-DIR := scripts/rewrite-core/originals
STDLIB-ORIGINALS := $(wildcard $(STDLIB-ORIGINALS-DIR)/*.clj)
STDLIB-NAMES := $(STDLIB-ORIGINALS:scripts/rewrite-core/originals/%=%)
STDLIB-ORIGINALS := $(STDLIB-NAMES:%=scripts/rewrite-core/originals/,%)
STDLIB-TARGETS := $(addprefix pkg/stdlib/clojure/,$(STDLIB-NAMES:.clj=.glj))

AOT-NAMESPACES := \
	clojure.core \
	clojure.core.async \
	clojure.string \
	clojure.template \
	clojure.test \
	clojure.uuid \
	clojure.walk \
	glojure.go.io \
	glojure.go.types \
	clojure.set \
	clojure.math \
	$(EXTRA-AOT-NAMESPACES)

OS-TYPE := $(shell bash -c 'echo $$OSTYPE')
OS-NAME := \
  $(if $(findstring darwin,$(OS-TYPE))\
	,macos,$(if $(findstring linux,$(OS-TYPE))\
	,linux,$(if $(findstring freebsd,$(OS-TYPE))\
	,freebsd,$(if $(findstring netbsd,$(OS-TYPE))\
	,netbsd,$(if $(findstring openbsd,$(OS-TYPE))\
	,openbsd,$(if $(findstring dragonfly,$(OS-TYPE))\
	,dragonfly,))))))
ARCH-TYPE := $(shell bash -c 'echo $$MACHTYPE')
ARCH-NAME := \
  $(if $(or $(findstring arm64,$(ARCH-TYPE)),\
	          $(findstring aarch64,$(ARCH-TYPE)))\
	,arm64,$(if $(findstring x86_64,$(ARCH-TYPE)),int64,))

ifdef OS-NAME
ifdef ARCH-NAME
OS-ARCH := $(OS-NAME)-$(ARCH-NAME)
OA-linux-arm64 := linux_arm64
OA-linux-int64 := linux_amd64
OA-macos-arm64 := darwin_arm64
OA-macos-int64 := darwin_amd64
OA-freebsd-arm64 := freebsd_arm64
OA-freebsd-int64 := freebsd_amd64
OA-openbsd-arm64 := openbsd_arm64
OA-openbsd-int64 := openbsd_amd64
OA-netbsd-arm64 := netbsd_arm64
OA-netbsd-int64 := netbsd_amd64
OA-dragonfly-int64 := dragonfly_amd64
GLJ-CMD := bin/$(OA-$(OS-ARCH))/glj
endif
endif

TEST-GLJ-DIR := test/glojure
TEST-GLJ-FILES := $(shell find $(TEST-GLJ-DIR) -name '*.glj' -o -name '*.clj' | sort)
TEST-GLJ-TARGETS := $(addsuffix .test,$(TEST-GLJ-FILES))
TEST-SUITE-REPO := https://github.com/glojurelang/clojure-test-suite.git
TEST-SUITE-BRANCH := glojure
TEST-SUITE-DIR := test/clojure-test-suite
TEST-SUITE-FILE := test-glojure.glj
TEST-SUITE-EXPECT-FAILURES ?= 0
TEST-SUITE-EXPECT-ERRORS ?= 0
TEST-SUITE-EXPECT-LOAD-ERRORS ?= 6

MAKES-CLEAN := \
  report.html \
  bin/ \
  doc/benchmark/ \
  doc/repl/glj.wasm \
  benchmark/interpreter/__pycache__/ \
  scripts/rewrite-core/.cpcache/ \
  $(TEST-SUITE-DIR) \

MAKES-REALCLEAN += \
  dist/ \
  .clj-kondo/ \
  .lsp/ \
  .vscode/

GO-PLATFORMS := \
	darwin_arm64 \
	darwin_amd64 \
	linux_arm64 \
	linux_amd64 \
	linux_arm \
	linux_riscv64 \
	linux_ppc64le \
	linux_s390x \
	linux_386 \
	windows_arm64 \
	windows_arm \
	windows_amd64 \
	windows_386 \
	freebsd_arm64 \
	freebsd_amd64 \
	freebsd_386 \
	openbsd_arm64 \
	openbsd_amd64 \
	netbsd_arm64 \
	netbsd_amd64 \
	dragonfly_amd64 \
	plan9_amd64 \
	plan9_386 \
	plan9_arm \
	js_wasm \
	wasip1_wasm \
	$(EXTRA-GO-PLATFORMS)

# Disabled: solaris_amd64 (syscall.Syscall6 cross-compilation issue)
# Disabled: illumos_amd64 (syscall.Syscall6 cross-compilation issue)

GLJ-IMPORTS=$(foreach platform,$(GO-PLATFORMS) \
              ,pkg/gen/gljimports/gljimports_$(platform).go)

# wasm should have .wasm suffix; others should not
GLJ-BINS=$(foreach platform,$(GO-PLATFORMS) \
	   ,bin/$(platform)/glj$(if $(findstring wasm,$(platform)),.wasm,))

ALL-TARGETS := \
	$(if $(force),update-clojure-sources) \
	stdlib-targets \
	generate \
	aot \
	glj-imports \
	glj-bins \

#-------------------------------------------------------------------------------
# Dummy target for commands like:
#   make all force=1
#   make stdlib-targets force=1
force:

all: $(ALL-TARGETS)

stdlib-targets: $(STDLIB-TARGETS)

rewrite-delta:
	@for name in $(STDLIB-NAMES); do \
	  orig=$(STDLIB-ORIGINALS-DIR)/$$name; \
	  gen=pkg/stdlib/clojure/$${name%.clj}.glj; \
	  n=$$(diff $$orig $$gen | grep -c '^[<>]'); \
	  printf '%6d  %s\n' $$n $$name; \
	done

stdlib-present:
	@for file in $(STDLIB-TARGETS); do \
	  test -f "$$file" || { \
	    echo "missing committed stdlib source: $$file" >&2; \
	    exit 1; \
	  }; \
	done

generate: $(GO)
	go generate ./...

aot: $(GO) stdlib-present
	GLOJURE_USE_AOT=false \
	GLOJURE_STDLIB_PATH=./pkg/stdlib \
	go run -tags glj_no_aot_stdlib ./cmd/glj \
	<<<"(map compile '[$(AOT-NAMESPACES)])"

glj-imports: $(GLJ-IMPORTS)

glj-bins: $(GLJ-BINS)

build: $(GLJ-CMD)

pkg/gen/gljimports/gljimports_%.go: \
	  ./scripts/gen-gljimports.sh \
	  ./cmd/gen-import-interop/main.go \
	  ./internal/genpkg/genpkg.go \
	  $(wildcard ./pkg/lang/*.go) \
	  $(wildcard ./pkg/runtime/*.go) \
	  $(if $(force),force)
	@echo "Generating $@"
	./scripts/gen-gljimports.sh $@ $* go

pkg/stdlib/clojure/%.glj: \
	  scripts/rewrite-core/originals/%.clj \
	  scripts/rewrite-core/run.sh \
	  scripts/rewrite-core/rewrite.clj \
	  $(if $(force),force) \
	  | $(BB)
	@echo "Rewriting $< to $@"
	@mkdir -p $(dir $@)
	tmp=$@.tmp; \
	  BB="$(BB)" scripts/rewrite-core/run.sh $< > $$tmp && \
	  mv $$tmp $@

bin/%/glj: generate \
	  $(wildcard ./cmd/glj/*.go) \
	  $(wildcard ./pkg/**/*.go) \
	  $(wildcard ./internal/**/*.go) \
	  $(if $(force),force)
	@echo "Building $@"
	@mkdir -p $(dir $@)
	scripts/build-glj.sh $@ $*

bin/%/glj.wasm: $(GO) \
	  $(wildcard ./cmd/glj/*.go) \
	  $(wildcard ./pkg/**/*.go) \
	  $(wildcard ./internal/**/*.go) \
	  $(if $(force),force)
	@echo "Building $@"
	@mkdir -p $(dir $@)
	scripts/build-glj.sh $@ $*

vet: $(GO)
	go vet ./...

# vet is disabled until we fix errors in generated code
test: \
  test-rewrite-core \
  test-aot-runtime \
  test-aot-codegen \
  test-glj \
  test-repl-wasm \
  test-repl-bsd  # vet
	($(MAKE) test-suite v=1 || $(MAKE) test-suite v=1) || $(MAKE) test-suite v=1

test-rewrite-core: $(BB)
	BB="$(BB)" scripts/rewrite-core/run.sh \
	  scripts/rewrite-core/test/non-core.clj | \
	  cmp - scripts/rewrite-core/test/non-core.glj

TEST-COMPARE-LOAD := $(shell \
	processors=$$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2); \
	awk -v processors="$$processors" \
	  'BEGIN { threshold = processors * 0.75; \
	           print (threshold < 1 ? 1 : threshold) }')

test-compare: $(YS)
	@scripts/make-test-compare \
	  '$(if $(with),$(with),origin/main)' '$(file)' \
	  '$(if $(load),$(load),$(TEST-COMPARE-LOAD))'

test-aot-runtime: $(GO)
	go test -tags glj_aot_runtime ./pkg/glj ./pkg/gljmain ./pkg/runtime

test-aot-codegen: $(GO)
	GLOJURE_USE_AOT=false go test -tags glj_no_aot_stdlib \
	  ./pkg/runtime -run '^TestPortableStdlibCodegenDiagnostics$$'

.PHONY: test-repl-wasm
test-repl-wasm: $(GO)
	GOOS=js GOARCH=wasm CGO_ENABLED=0 go build ./pkg/repl

.PHONY: test-repl-bsd
test-repl-bsd: $(GO)
	@set -e; \
	for target in \
	  dragonfly/amd64 \
	  freebsd/386 freebsd/amd64 freebsd/arm64 \
	  netbsd/amd64 netbsd/arm64 \
	  openbsd/amd64 openbsd/arm64; do \
	  echo "Building pkg/repl for $$target"; \
	  GOOS=$${target%/*} GOARCH=$${target#*/} CGO_ENABLED=0 \
	    go build ./pkg/repl; \
	done

.PHONY: test-aot test-suite-aot
test-aot: test-aot-runtime test-aot-codegen test-glj
	$(MAKE) test-suite-aot

test-suite-aot: $(GO) stdlib-present generate aot $(TEST-SUITE-DIR)
	cd $(TEST-SUITE-DIR) && git checkout $(TEST-SUITE-BRANCH)
	TEST_SUITE_EXPECT_FAILURES=$(TEST-SUITE-EXPECT-FAILURES) \
	TEST_SUITE_EXPECT_ERRORS=$(TEST-SUITE-EXPECT-ERRORS) \
	TEST_SUITE_EXPECT_LOAD_ERRORS=$(TEST-SUITE-EXPECT-LOAD-ERRORS) \
	  scripts/test-suite-aot $(abspath $(TEST-SUITE-DIR))

test-glj: $(TEST-GLJ-TARGETS)

$(TEST-SUITE-DIR):
	git clone --branch $(TEST-SUITE-BRANCH) $(TEST-SUITE-REPO) $@

test-suite: $(GLJ-CMD) $(TEST-SUITE-DIR)
	cd $(TEST-SUITE-DIR) && git checkout $(TEST-SUITE-BRANCH)
	cd $(TEST-SUITE-DIR) && \
	  $(abspath $<) $(TEST-SUITE-FILE) \
	    $(if $(TEST-SUITE-EXPECT-FAILURES),--expect-failures $(TEST-SUITE-EXPECT-FAILURES)) \
	    $(if $(TEST-SUITE-EXPECT-ERRORS),--expect-errors $(TEST-SUITE-EXPECT-ERRORS)) \
	    --expect-load-errors $(TEST-SUITE-EXPECT-LOAD-ERRORS) \
	    $(if $(v),,2>/dev/null)

$(TEST-GLJ-TARGETS): $(GLJ-CMD)
	$< $(basename $@)

format: $(GO)
	@if go fmt ./... | grep -q ''; then \
	  echo "Files were formatted. Please commit the changes."; \
	  exit 1; \
	fi

# Native binary benchmarks: Glojure vs GraalVM native-image.
# See benchmark/native/README.md.
BENCH-DIR := benchmark/native
# The Gloat that gloat.mk installs under .cache/ (GLOAT-VERSION).
BENCH-GLOAT ?= $(GLOAT)
BENCH-GLOAT-DEP := $(filter $(GLOAT),$(BENCH-GLOAT))
# BENCH-RUNS and BENCH-CPUS override config.yaml of the data branch.
BENCH-JOBS ?= 1
BENCH-PORT ?= 8642
BENCH-USER ?= $(USER)
# The data sets: a worktree of the branch benchmarks/<user>/<machine>.
BENCH-STORE := benchmarks
BENCH-CMD := go run ./$(BENCH-DIR)
# Measuring commands pause the LocalSearch file indexer of GNOME while
# they run, where it is installed. The builds give it a lot to index.
BENCH-QUIET := \
  $(if $(shell command -v localsearch),localsearch inhibit --)
PUBLISH-REMOTE ?= origin
BENCH-SITE-DIR := doc/benchmark
BENCH-SITE-REPO ?= glojurelang/glojure
BENCH-SITE-BRANCH ?= \
  benchmarks/ingy/linux-amd64-13th-gen-intel-core-i7-1365u
BENCH-ARGS = \
  -gloat $(BENCH-GLOAT) \
  $(if $(BENCH-RUNS),-runs $(BENCH-RUNS)) \
  $(if $(BENCH-CPUS),-cpus $(BENCH-CPUS)) \
  $(if $(BENCH-NOISY),-noisy) \
  -jobs $(BENCH-JOBS) \
  -port $(BENCH-PORT) \
  -store $(BENCH-STORE) \
  $(if $(BENCH-WORKLOADS),-workload '$(BENCH-WORKLOADS)') \
  $(if $(BENCH-VARIANTS),-variant $(BENCH-VARIANTS)) \
  $(if $(BENCH-MACHINE),-machine $(BENCH-MACHINE)) \
  $(if $(BENCH-QUICK),-quick) \
  $(if $(BENCH-FORCE),-force) \
  $(if $(c),-commit $(c)) \
  $(if $(old),-old $(old)) \
  $(if $(new),-new $(new))

# Build the binaries (Glojure and GraalVM -O3, or BENCH-VARIANTS).
bench-build: $(GO) $(GLJ-CMD) $(BENCH-GLOAT-DEP) | $(BENCH-STORE)
	$(BENCH-CMD) build $(BENCH-ARGS)

# Measure what c names and store the data set: c=current (the worktree),
# c=HEAD, c=<tag> or c=<commit>.
bench-data: bench-commit $(GLJ-CMD) $(BENCH-GLOAT-DEP) | $(BENCH-STORE)
	$(BENCH-QUIET) $(BENCH-CMD) data $(BENCH-ARGS)

# Measure two commits together, round by round, and store both data
# sets: make bench-compare old=v0.7.25 new=current
bench-compare: $(GO) $(GLJ-CMD) $(BENCH-GLOAT-DEP) | $(BENCH-STORE)
	$(BENCH-QUIET) $(BENCH-CMD) compare $(BENCH-ARGS)

# Measure every GraalVM level once. The page compares a data set that
# lacks -O1 and -O2 with these times, scaled by its own -O3 times.
bench-graalvm: $(GO) $(BENCH-GLOAT-DEP) | $(BENCH-STORE)
	$(BENCH-QUIET) $(BENCH-CMD) graalvm $(BENCH-ARGS)

# Stop before anything is built when c is missing or not a commit.
bench-commit: $(GO) $(BENCH-GLOAT-DEP)
	@$(BENCH-CMD) check $(BENCH-ARGS)

# Serve the page that compares two stored data sets.
bench-serve: $(GO) $(BENCH-GLOAT-DEP) | $(BENCH-STORE)
	$(BENCH-CMD) serve $(BENCH-ARGS)

# Write the list of data sets that the published page reads.
bench-index: $(GO) | $(BENCH-STORE)
	@$(BENCH-CMD) index $(BENCH-ARGS)

# Write the page as static files for the web site. It reads its data
# from the branch BENCH-SITE-BRANCH of BENCH-SITE-REPO when viewed.
bench-site: $(GO)
	$(BENCH-CMD) site $(BENCH-ARGS) -out $(BENCH-SITE-DIR) \
	  -site-repo $(BENCH-SITE-REPO) -site-branch $(BENCH-SITE-BRANCH)

# Build the web site in ./doc/: the REPL and the benchmark page.
site: bin/js_wasm/glj.wasm bench-site
	cp $< doc/repl/

# Publish ./doc/ on the gh-pages branch of PUBLISH-REMOTE, which GitHub
# Pages serves.
publish: site
	scripts/publish-site $(PUBLISH-REMOTE)

# Check out the data branch of this user and machine as a worktree.
$(BENCH-STORE): | $(GO)
	$(BENCH-DIR)/bin/bench-worktree $@ \
	  benchmarks/$(BENCH-USER)/$$($(BENCH-CMD) machine $(BENCH-ARGS))

# Remove the data worktree (or the link to it). The data branch and its
# commits stay; files that were not committed there are lost.
realclean::
	@if [[ -e $(BENCH-STORE) || -L $(BENCH-STORE) ]]; then \
	  set -x; \
	  $(RM) -r $(BENCH-STORE); \
	fi
	git worktree prune

update-clojure-sources:
	scripts/rewrite-core/update-clojure-sources.sh \
	  $(CLOJURE-STDLIB-VERSION)

RELEASE-PLATFORMS := \
  linux_amd64 \
  linux_arm64 \
  darwin_amd64 \
  darwin_arm64 \
  windows_amd64 \
  $(EXTRA-RELEASE-PLATFORMS)

RELEASE-BINS := $(foreach p,$(RELEASE-PLATFORMS),bin/$(p)/glj)
RELEASE-ASSET-windows_amd64 := win-amd64
release-asset = $(or $(RELEASE-ASSET-$1),$1)

# Long-form command-line variables take precedence over their aliases.
RELEASE-VERSION := \
  $(strip $(if $(filter command line,$(origin VERSION)),$(VERSION),\
    $(if $(filter command line,$(origin v)),$(v))))

release-dist:
	@$(if $(RELEASE-VERSION),,\
	  $(error v or VERSION is required on the command line))
	$(eval RELEASE_VER := $(patsubst v%,%,$(RELEASE-VERSION)))
	GLJ_VERSION=v$(RELEASE_VER) $(MAKE) generate aot glj-imports $(RELEASE-BINS)
	mkdir -p dist
	$(foreach p,$(RELEASE-PLATFORMS), \
	  tar -czf \
	    dist/glj-$(RELEASE_VER)-$(call release-asset,$(p)).tar.gz \
	    -C bin/$(p) glj ;)
ifdef RELEASE-PLAN9-AMD64
	@echo "Building Plan 9/amd64 binary (nospinbitmutex)"
	mkdir -p bin/plan9_amd64
	CGO_ENABLED=0 GOOS=plan9 GOARCH=amd64 \
	  GOEXPERIMENT=nospinbitmutex \
	  go build -o bin/plan9_amd64/glj ./cmd/glj
	tar -czf dist/glj-$(RELEASE_VER)-plan9_amd64.tar.gz -C bin/plan9_amd64 glj
endif

remote ?= origin
release-branch ?= main
git-push:
	$(eval HTTPS-URL := $(shell git remote get-url $(remote)))
	$(eval SSH-URL := $(subst https://github.com/,git@github.com:,$(HTTPS-URL)))
	git push $(SSH-URL) $(shell git rev-parse --abbrev-ref HEAD)

release: $(GH)
	@$(if $(RELEASE-VERSION),,\
	  $(error v or VERSION is required on the command line))
	$(eval RELEASE_VER := $(patsubst v%,%,$(RELEASE-VERSION)))
	@echo "=== Release v$(RELEASE_VER) ==="
	$(MAKE) clean
	$(MAKE) generate aot
	$(MAKE) glj-imports force=1
	GLJ_VERSION=v$(RELEASE_VER) $(MAKE) build
	($(MAKE) test || $(MAKE) test) || $(MAKE) test
	git add -A
	git diff --cached --quiet || \
	  git commit -m "Builds for v$(RELEASE_VER)"
	$(MAKE) release-dist VERSION=$(RELEASE-VERSION)
	git tag -f -a v$(RELEASE_VER) -m "Release v$(RELEASE_VER)"
ifeq ($(release-branch),main)
	git push $(remote) HEAD:$(release-branch)
else
	git fetch $(remote) $(release-branch)
	git push --force-with-lease=refs/heads/$(release-branch) \
	  $(remote) HEAD:$(release-branch)
endif
	git push $(remote) v$(RELEASE_VER)
	$(GH) release create v$(RELEASE_VER) \
	  --repo glojurelang/glojure \
	  --title "v$(RELEASE_VER)" \
	  $(if $(findstring -rc,$(RELEASE_VER)),--prerelease,) \
	  --generate-notes \
	  dist/glj-$(RELEASE_VER)-*.tar.gz
	@echo "=== Release v$(RELEASE_VER) complete ==="
