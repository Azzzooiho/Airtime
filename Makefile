# SPDX-License-Identifier: AGPL-3.0-or-later
SHELL := /bin/bash
VERSION ?= 0.0.0-dev
LDFLAGS := -s -w -X github.com/azzzooiho/airtime/internal/version.Version=$(VERSION)
# Only for the update tests: trust this key instead of internal/release/signing.pub.
ifdef TEST_SIGNING_KEY
LDFLAGS += -X github.com/azzzooiho/airtime/internal/release.testKey=$(TEST_SIGNING_KEY)
endif

.PHONY: web build licences deb check e2e test-install clean

web: ## build the pages
	npm --prefix web run build

build: ## build the programs into bin/ (run `make web` first)
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/airtime ./cmd/airtime
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/airtime-helper ./cmd/airtime-helper

licences: ## collect the licences, and refuse unknown ones
	node scripts/licences.mjs

deb: ## build dist/airtime_VERSION_amd64.deb (run `make build licences` first)
	AIRTIME_VERSION='$(VERSION)' nfpm package --packager deb --target 'dist/airtime_$(VERSION)_amd64.deb'

check: ## the quick checks
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test ./...
	npm --prefix web run lint
	npm --prefix web test
	shellcheck packaging/install.sh packaging/bin/* packaging/deb/* test/*/*.sh

e2e: web ## use the app in a real browser
	node test/e2e/run.mjs

test-install: ## install, update and undo on clean Debian machines (needs Docker)
	test/install/build.sh dist/test
	test/install/run.sh debian:12 dist/test
	test/install/run.sh debian:13 dist/test

clean:
	rm -rf bin dist
