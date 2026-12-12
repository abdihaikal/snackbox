.DEFAULT_GOAL := run
.PHONY: run build test race vet fmt-check check smoke security fuzz modules
run:
	go run ./cmd/snackbox
modules:
	go mod download
	go mod verify
build:
	mkdir -p bin
	CGO_ENABLED=0 go build -mod=readonly -trimpath -o bin/snackbox ./cmd/snackbox
test:
	go test -mod=readonly -count=1 -coverpkg=./... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
race:
	go test -mod=readonly -race -count=1 ./...
vet:
	go vet -mod=readonly ./...
fmt-check:
	@test -z "$$(gofmt -l cmd internal)" || (gofmt -l cmd internal; exit 1)
fuzz:
	go test -mod=readonly ./internal/domain -run=^$$ -fuzz=FuzzConfigPrice -fuzztime=3s -parallel=2
smoke:
	bash scripts/smoke.sh
check: modules fmt-check vet test race fuzz build smoke
security:
	govulncheck ./...
