run:
	go run ./cmd/flightsim

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...
