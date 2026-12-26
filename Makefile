# Benchmark data of one user and machine.
# See benchmark/native/README.md on the code branches.
#
#   make commit           commit every new or changed file
#   make commit m='...'   the same, with your own subject line
#   make push             push to the remote this branch tracks
#   make push r=<remote>  push to a remote for the first time

R := https://github.com/makeplus/makes
M := .cache/makes
$(shell [ -d '$M' ] || git clone -q $R '$M')

include $M/init.mk
include $M/clean.mk
include $M/shell.mk

BRANCH := $(shell git branch --show-current)
REMOTE := $(or $(r),$(shell git config branch.$(BRANCH).remote))

# The list of data sets that the published page reads is written by
# the runner, which lives on the code branch around this worktree.
commit:
	@if [[ -f ../benchmark/native/main.go ]]; then \
	  $(MAKE) --no-print-directory -C .. bench-index; \
	fi
	@git add -A .
	@if git diff --cached --quiet; then \
	  echo 'Nothing to commit'; \
	  exit 0; \
	fi; \
	new=($$(git diff --cached --name-only --diff-filter=A -- \
	  ':(glob)*.yaml')); \
	subject='Update benchmark data'; \
	if [[ $${#new[@]} -eq 1 ]]; then \
	  subject="Add benchmark data for $${new[0]%.yaml}"; \
	fi; \
	git commit -q -m "$(or $(m),$$subject)" \
	  -m "Files changed:" \
	  -m "$$(git diff --cached --name-status)"; \
	git log -1 --stat

push:
	@if [[ -z '$(REMOTE)' ]]; then \
	  echo 'This branch tracks no remote yet. Pick one of:'; \
	  git remote -v | grep '(push)'; \
	  echo "and run: make push r=<remote>"; \
	  exit 1; \
	fi
	git push -u $(REMOTE) $(BRANCH)
