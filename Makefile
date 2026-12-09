include .env
export 

GOVULNCHECK=go run golang.org/x/vuln/cmd/govulncheck@latest

.PHONY: token run-api run-worker-ingest run-worker-playlist web-install web-build web-test lint test govulncheck govulncheck-fix docker-api-build docker-worker-build


token:
	go run cmd/token/main.go

worker-ingest:
	WORKER_TASK=ingest go run ./cmd/worker

run-api:
	go run ./cmd/api

run-worker-ingest:
	WORKER_TASK=ingest go run ./cmd/worker

run-worker-playlist:
	WORKER_TASK=playlist go run ./cmd/worker

web-install:
	cd web && npm ci --registry=https://packagefeedproxy.microsoft.io/npm/

web-build:
	cd web && npm run build

web-test:
	cd web && npm test

lint:
	golangci-lint run ./...

test:
	go test ./...

govulncheck:
	$(GOVULNCHECK) ./...

govulncheck-fix:
	go get go@latest
	go get -u ./...
	go mod tidy
	$(MAKE) govulncheck

docker-api-build:
	docker build -f ./api/Dockerfile -t jetzlstorfer/plattentests-api:latest .

docker-worker-build:
	docker build -f ./worker/Dockerfile -t jetzlstorfer/plattentests-worker:latest .
