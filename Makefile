# pdfviewer — build & install
#
# Common targets:
#   make build      build ./pdfviewer
#   make install    install to $(PREFIX)/bin  (PREFIX defaults to /usr/local)
#   make test       run the test suite
#   make run        build and run against testdata/sample.pdf
#   make fmt vet    format / vet
#   make clean      remove the built binary

BINARY  := pdfviewer
PREFIX  ?= /usr/local
BINDIR  := $(DESTDIR)$(PREFIX)/bin

# Inject a version string if git is available; harmless otherwise.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
GOFLAGS ?=
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: all build install uninstall test run fmt vet tidy clean

all: build

build:
	CGO_ENABLED=1 go build $(GOFLAGS) $(LDFLAGS) -o $(BINARY) .

# Install the binary. Uses `install` to create BINDIR as needed; you may need
# sudo for system prefixes (e.g. sudo make install) or set PREFIX=$HOME/.local.
install: build
	install -d $(BINDIR)
	install -m 0755 $(BINARY) $(BINDIR)/$(BINARY)
	@echo "installed $(BINDIR)/$(BINARY)"

uninstall:
	rm -f $(BINDIR)/$(BINARY)

test:
	go test ./...

run: build
	./$(BINARY) testdata/sample.pdf

fmt:
	gofmt -w .

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -f $(BINARY)
