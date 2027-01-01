# SPDX-License-Identifier: Apache-2.0
#
# sapf-cli and sapf-mcp-server
#
#   make build-nosdk   no SAP NW RFC SDK needed (HTTP and mock mode)
#   make build         with the SDK (needs SAPNWRFC_HOME, see docs/install-sdk.md)
#   make doctor        check the SDK setup
#   make test          vet + tests, no SAP, no SDK, no network
#   make clean

.PHONY: all build build-nosdk doctor test fmt clean help

all: build-nosdk

build:
	@./scripts/build.sh sdk

build-nosdk:
	@./scripts/build.sh nosdk

doctor:
	@./scripts/check-sdk.sh

test:
	@./scripts/test.sh

fmt:
	@gofmt -l -w cmd internal pkg

clean:
	@rm -rf build
	@echo "build/ removed"

help:
	@echo "make build-nosdk  Build without the SAP NW RFC SDK (HTTP and mock mode)"
	@echo "make build        Build with the SDK; set SAPNWRFC_HOME first (see docs/install-sdk.md)"
	@echo "make doctor       Check the SDK setup and print the fix"
	@echo "make test         go vet and go test with -tags nosdk in an empty HOME"
	@echo "make clean        Remove build/"
