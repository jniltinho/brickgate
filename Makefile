# BrickGate — build and test.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X brickgate/internal/server.Version=$(VERSION)
export VITE_VERSION := $(VERSION)
NETLAB  := brickgate-netlab

.PHONY: deps frontend build deb test check test-integration test-snort test-mariadb test-browser screenshots diagrams iso test-iso vm vm-ntopng vm-password vm-test lab

deps: ## Go modules and the frontend's packages
	go mod download
	cd frontend && npm ci --no-audit --no-fund

frontend: ## build the console into web/dist (embedded in the binary)
	cd frontend && npx vp build

build: frontend ## bin/brickgate
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/brickgate .

test: ## Go and frontend unit tests
	go test ./...
	cd frontend && npx vp test

check: ## format, vet and lint
	@test -z "$$(gofmt -l cmd internal main.go web)" || { gofmt -l cmd internal main.go web; echo "gofmt: files above need formatting"; exit 1; }
	go vet ./...
	go vet -tags=integration ./...
	go vet -tags=browser ./internal/browser
	go vet -tags=lab ./internal/lab
	cd frontend && npx vp check

LAB = ./internal/netlab ./internal/render ./internal/agent ./cmd

# Real packets through nftables in network namespaces, inside Debian 13 containers: nothing touches this machine.
test-integration: test-mariadb
	rm -rf bin/lab && mkdir -p bin/lab && CGO_ENABLED=0 go test -c -tags=integration -o bin/lab/ $(LAB)
	docker build -q -t $(NETLAB) docker/netlab
	docker/netlab/run.sh

# Snort reads the configuration that we write. RULES=file has it read another file of rules too.
SNORT_DEB = dist/brickgate-snort_amd64.deb
$(SNORT_DEB): $(wildcard packaging/snort/* packaging/snort/openssl/*)
	mkdir -p dist && docker run --rm -v $(CURDIR)/packaging/snort:/pkg:ro -v $(CURDIR)/dist:/out debian:13 sh /pkg/build.sh /out

test-snort: $(SNORT_DEB)
	mkdir -p bin/snort && CGO_ENABLED=0 go test -c -tags=integration -o bin/snort/render.test ./internal/render
	cp $(SNORT_DEB) bin/snort/snort.deb
	printf 'FROM debian:13-slim\nCOPY snort.deb /\nRUN apt-get update -q && apt-get install -qy --no-install-recommends /snort.deb\n' | docker build -q -t brickgate-snortlab -f - bin/snort
	docker run --rm --network=none -v $(CURDIR)/bin/snort:/lab:ro $(if $(RULES),-v $(abspath $(RULES)):/rules:ro -e BRICKGATE_RULES=/rules) \
		-e BRICKGATE_SNORT=1 brickgate-snortlab /lab/render.test -test.v -test.run '^TestLabSnort$$'

# The console in Google Chrome, with the real server and agent over a machine that exists only in memory.
test-browser: frontend
	go test -tags=browser -count=1 -v ./internal/browser

screenshots: frontend ## the pictures of the README, with invented data
	mkdir -p docs/screenshots
	LANGUAGE=en LANG=en_US.UTF-8 SCREENS=$(CURDIR)/docs/screenshots go test -tags=browser -count=1 -run 'TestBrowser/parts/(screens|setup)$$' ./internal/browser

diagrams: ## the diagrams of docs/ (needs Pillow, rsvg-convert and Noto Sans)
	python3 docs/diagrams/make.py

# The database tests on MariaDB, in a container that is gone at the end.
test-mariadb:
	@set -e; id=$$(docker run -d --rm -e MARIADB_ROOT_PASSWORD=test -e MARIADB_DATABASE=test -p 127.0.0.1::3306 --tmpfs /var/lib/mysql mariadb:11.4); \
	trap 'docker stop -t 1 $$id >/dev/null' EXIT; \
	port=$$(docker port $$id 3306 | cut -d: -f2); \
	for i in $$(seq 60); do docker exec $$id healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1 && break; sleep 0.5; done; \
	BRICKGATE_TEST_MARIADB="root:test@tcp(127.0.0.1:$$port)/test" go test -v -count=1 -run MariaDB ./internal/store ./internal/server

# 0.1.0 of a tag; 0.1.0+12.gc2ebe14 after it
DEB_VERSION = $(shell echo "$(VERSION)" | sed -E 's/^v//; s/-([0-9]+)-g/+\1.g/; s/-dirty$$/.dirty/')
deb: build ## dist/brickgate_amd64.deb (needs nfpm)
	mkdir -p dist && DEB_VERSION="$(DEB_VERSION)" nfpm package -f packaging/nfpm.yaml -p deb -t dist/brickgate_amd64.deb

iso: deb $(SNORT_DEB) ## dist/brickgate-VERSION-amd64.iso: Debian 13 with brickgate, to install on an empty machine (needs docker)
	sh packaging/iso/make.sh "$(DEB_VERSION)"

test-iso: ## installs the newest image of dist/ in new VirtualBox machines (BIOS, UEFI, Secure Boot) and tries it
	cd vagrant && vagrant halt gate && vagrant up lan wan
	python3 packaging/iso/test.py "$$(ls -t dist/brickgate-*-amd64.iso | head -n 1)"

vm: deb ## Debian 13 firewall in VirtualBox, with this build: https://127.0.0.1:4445
	cd vagrant && vagrant up fw --no-provision && vagrant provision fw

vm-ntopng: ## installs ntopng there, from the repository of ntop.org; the machine restarts
	cd vagrant && vagrant reload fw --provision-with ntopng

vm-password: ## of the user "admin" of that machine
	@cd vagrant && vagrant ssh fw -c 'sudo cat /root/console-password'

vm-test: ## the packet tests inside a virtual machine; vm-test T=pattern for some of them
	rm -rf bin/lab && mkdir -p bin/lab && CGO_ENABLED=0 go test -c -tags=integration -o bin/lab/ $(LAB)
	cd vagrant && vagrant up lab && vagrant rsync lab && \
	vagrant ssh lab -c 'cd /src && sudo docker build -q -t $(NETLAB) docker/netlab && sudo docker/netlab/run.sh "$(T)"'

lab: deb ## the package between a host of the LAN and one of the Internet, and what may go wrong; tunnels between two of them
	cd vagrant && vagrant up gate lan wan branch ubuntu server
	go test -tags=lab -count=1 -v -timeout 20m ./internal/lab
