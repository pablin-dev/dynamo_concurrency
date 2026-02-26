.PHONY: all build fmt lint test podman-build podman-compose-up podman-compose-down podman-compose-logs clean

# Go application name
APP_NAME := scheduler

# Default Go build flags
GO_BUILD_FLAGS := -v -o dist/$(APP_NAME) ./cmd/$(APP_NAME)

# Default Go test flags
GO_TEST_FLAGS := -race -v

all: build fmt lint test

build:
	@echo "Building Go application..."
	@mkdir -p dist
	@go build $(GO_BUILD_FLAGS)
	@ginkgo build -r ./...

fmt:
	@echo "Formatting Go code..."
	@go fmt ./...

lint:
	@echo "Linting Go code..."
	@go install golang.org/x/lint/golint@latest || true # Install golint if not present
	@golint ./cmd/... ./internal/... ./stress_test/... || true # Lint only project code, exclude vendor

test:
	@echo "Running Ginkgo stress tests..."
	@ginkgo --trace -p -randomize-all --output-interceptor-mode=none -v stress_test/

podman-build:
	@echo "Building image using Podman..."
	@podman build -t dynamostress-scheduler .

podman-compose-up:
	@echo "Starting services using Podman Compose..."
	@echo "WARNING: podman-compose must be installed for this to work."
	@podman-compose up --build -d

podman-compose-down:
	@echo "Stopping services using Podman Compose..."
	@podman-compose down

podman-compose-logs:
	@echo "Viewing Podman Compose logs (Ctrl+C to exit)..."
	@podman-compose logs -f

clean:
	@echo "Cleaning up..."
	@go clean
	@rm -f $(APP_NAME)
	@rm -rf bin
	@rm -rf dist
	@echo "Attempting to clean up Podman Compose services..."
	@podman-compose down --volumes --rmi all || true
	@rm -rf .ginkgo-seed

