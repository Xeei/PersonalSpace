# Go tests and vet are scoped to cmd/ and internal/ so Go never walks web/node_modules.
GO_PKGS := ./cmd/... ./internal/...

.PHONY: build test test-go test-web eval-chat lint dev-server dev-web

## build: one binary, bin/personalspace, with the frontend bundled in
build: web/node_modules
	npm --prefix web run build
	go build -o bin/personalspace ./cmd/personalspace

## test: every Go and frontend test
test: test-go test-web

test-go:
	go test $(GO_PKGS)

test-web: web/node_modules
	npm --prefix web test

## eval-chat: 20 questions to the real DeepSeek about invented data; needs the API key, costs about a cent
eval-chat:
	go test -tags live -count=1 -v -run TestChatExam ./internal/deepseek

## lint: go vet, gofmt and TypeScript typechecking
lint: web/node_modules
	go vet $(GO_PKGS)
	@test -z "$$(gofmt -l cmd internal)" || (gofmt -l cmd internal; echo "gofmt needed"; exit 1)
	npm --prefix web run typecheck

## dev-server: run the Go server in the foreground (API on the configured port)
dev-server:
	go run ./cmd/personalspace serve

## dev-web: Vite dev server with instant reload; forwards /api to the Go server
dev-web: web/node_modules
	npm --prefix web run dev

web/node_modules: web/package.json web/package-lock.json
	npm --prefix web ci
	@touch web/node_modules
