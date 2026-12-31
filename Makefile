.PHONY: build run test test-unit test-e2e test-integration sqlc browser-keys lint fmt migrate-up migrate-down migrate-create docker-up docker-down clean

BINARY_NAME=pitaya-sync
BUILD_DIR=./bin
MIGRATIONS_DIR=./migrations
SIGN_IN_ASSETS=./internal/platform/pages/assets/sign-in
ACCOUNT_ASSETS=./internal/platform/pages/assets/account
WASM_FLAGS=-trimpath -buildvcs=false -ldflags="-s -w -buildid="
DATABASE_URL?=postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable
ENV_FILE?=.env.local

-include $(ENV_FILE)
export

build:
	go build -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/server

run: build
	$(BUILD_DIR)/$(BINARY_NAME)

test:
	go test ./... -v -race -count=1

test-unit:
	go test ./internal/... -race -count=1

test-e2e:
	docker compose --profile replicas up -d --wait postgres s3 mailpit || (docker compose logs s3; exit 1)
	./test/e2e/run.sh

test-integration:
	PITAYA_TEST_DATABASE_URL="$(DATABASE_URL)" go test -tags integration ./internal/platform/postgres/... -count=1

browser-keys: export GOTOOLCHAIN = go$(shell awk '/^go /{print $$2}' go.mod)
browser-keys:
	GOOS=js GOARCH=wasm go build $(WASM_FLAGS) -o $(SIGN_IN_ASSETS)/authkey.wasm ./internal/platform/authkey/wasm
	GOOS=js GOARCH=wasm go build $(WASM_FLAGS) -o $(ACCOUNT_ASSETS)/identity.wasm ./internal/platform/identity/wasm
	gzip -9 -n -f $(SIGN_IN_ASSETS)/authkey.wasm $(ACCOUNT_ASSETS)/identity.wasm
	chmod 644 $(SIGN_IN_ASSETS)/authkey.wasm.gz $(ACCOUNT_ASSETS)/identity.wasm.gz
	install -m 644 "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(SIGN_IN_ASSETS)/wasm_exec.js
	install -m 644 "$$(go env GOROOT)/LICENSE" $(SIGN_IN_ASSETS)/GO-LICENSE.txt

sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0 generate

test-coverage:
	go test ./... -race -coverprofile=coverage.out -covermode=atomic
	go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

migrate-up:
	PITAYA_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/server migrate up

migrate-down:
	PITAYA_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/server migrate down 1

migrate-create:
	@read -p "Migration name: " name; \
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $$name

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-reset:
	docker compose down -v
	docker compose up -d

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html
