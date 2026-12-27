# go-astaro — build and test.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X go-astaro/internal/server.Version=$(VERSION)
export VITE_VERSION := $(VERSION)
NETLAB  := go-astaro-netlab

.PHONY: deps frontend build test check test-integration test-mariadb

deps: ## Go modules and the frontend's packages
	go mod download
	cd frontend && npm ci --no-audit --no-fund

frontend: ## build the console into web/dist (embedded in the binary)
	cd frontend && npx vp build

build: frontend ## bin/go-astaro
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/go-astaro .

test: ## Go and frontend unit tests
	go test ./...
	cd frontend && npx vp test

check: ## format, vet and lint
	@test -z "$$(gofmt -l cmd internal main.go web)" || { gofmt -l cmd internal main.go web; echo "gofmt: files above need formatting"; exit 1; }
	go vet ./...
	go vet -tags=integration ./...
	cd frontend && npx vp check

# Real packets through nftables in network namespaces, inside a Debian 13 container: nothing touches this machine.
test-integration: test-mariadb
	CGO_ENABLED=0 go test -c -tags=integration -o bin/netlab.test ./internal/netlab
	docker build -q -t $(NETLAB) docker/netlab
	docker run --rm --privileged --network=none -v $(CURDIR)/bin/netlab.test:/netlab.test:ro $(NETLAB) /netlab.test -test.v

# The database tests on MariaDB, in a container that is gone at the end.
test-mariadb:
	@set -e; id=$$(docker run -d --rm -e MARIADB_ROOT_PASSWORD=test -e MARIADB_DATABASE=test -p 127.0.0.1::3306 --tmpfs /var/lib/mysql mariadb:11.4); \
	trap 'docker stop -t 1 $$id >/dev/null' EXIT; \
	port=$$(docker port $$id 3306 | cut -d: -f2); \
	for i in $$(seq 60); do docker exec $$id healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1 && break; sleep 0.5; done; \
	GO_ASTARO_TEST_MARIADB="root:test@tcp(127.0.0.1:$$port)/test" go test -v -count=1 -run MariaDB ./internal/store
