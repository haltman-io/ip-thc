GOCMD   ?= go
GOBUILD := $(GOCMD) build
GOTEST  := $(GOCMD) test
GOVET   := $(GOCMD) vet
GOFMT   := $(GOCMD) fmt

LDFLAGS := -s -w

BIN := ip-thc
MAIN := ./cmd/ip-thc

.PHONY: all build test vet fmt tidy clean

all: build

build:
	$(GOBUILD) -trimpath -ldflags "$(LDFLAGS)" -o ./$(BIN) $(MAIN)

test:
	$(GOTEST) -race ./...

vet:
	$(GOVET) ./...

fmt:
	$(GOFMT) ./...

tidy:
	$(GOCMD) mod tidy

clean:
	rm -f ./$(BIN)
