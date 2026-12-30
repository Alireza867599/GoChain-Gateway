.PHONY: run check up down demo integration build
run:
	go run ./cmd/api
build:
	go build ./...
check:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...
	go build -mod=readonly ./...
up:
	docker compose up --build --wait
	curl --retry 15 --retry-delay 1 --retry-connrefused -fsS http://127.0.0.1:8080/healthz
integration:
	go test -race -count=1 -tags=integration -v ./tests
demo: up
	$(MAKE) integration
down:
	docker compose down --volumes
