.PHONY: build test clean run-enrich run-serve lint

BINARY := spec-improver
PKG := github.com/timholm/spec-improver

build:
	go build -o $(BINARY) .

test:
	go test ./... -v -count=1

clean:
	rm -f $(BINARY) *.db

run-enrich: build
	./$(BINARY) enrich

run-serve: build
	./$(BINARY) serve

lint:
	go vet ./...
	@echo "lint passed"

install: build
	cp $(BINARY) /usr/local/bin/
