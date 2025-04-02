SHELL := /bin/bash
GO := go

.PHONY: all
all: genbindings

cmd/miqt-docker/miqt-docker: go.mod cmd/miqt-docker/*.go docker/*.Dockerfile
	$(GO) build -o cmd/miqt-docker/miqt-docker ./cmd/miqt-docker

.PHONY: clean-cache
clean-cache:
	rm -f cmd/genbindings/cachedir/*.json

cmd/genbindings/genbindings: go.mod cmd/genbindings/*.go
	$(GO) build -o cmd/genbindings/genbindings ./cmd/genbindings

.PHONY: genbindings
genbindings: cmd/miqt-docker/miqt-docker cmd/genbindings/genbindings
	cd cmd/genbindings && ../miqt-docker/miqt-docker genbindings ./genbindings

.PHONY: test-cmd
test-cmd: cmd/miqt-docker/miqt-docker
	./cmd/miqt-docker/miqt-docker genbindings go test ./cmd/...

.PHONY: build-all
build-all: cmd/miqt-docker/miqt-docker
	./cmd/miqt-docker/miqt-docker genbindings go build ./...

# reset-gen resets each seaqt submodule's version branch to its first commit,
# then overwrites the first commit's tree with master's contents.
reset-gen:
	git submodule update --init --recursive
	for name in gen/seaqt-*; do \
		branch=$$(git config -f .gitmodules submodule.$$name.branch); \
		first=$$(git -C $$name rev-list --max-parents=0 HEAD); \
		cd $$name && \
		git switch "$$branch" && \
		git reset --hard "$$first" && \
		git checkout master -- . && \
		git add -A && \
		git commit --amend --no-edit && \
		cd ../..; \
	done
