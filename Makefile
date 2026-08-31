# ==============================================================================
# Organice Makefile
# OS-Agnostic Build & Installation System (Windows, macOS, Linux)
# ==============================================================================

# Application details
APP_NAME    := organice
MODULE      := github.com/hariharen9/organice
CMD_DIR     := ./cmd/organice
BUILD_DIR   := ./bin

# Versioning
VERSION     ?= $(shell git describe --tags --always 2>/dev/null || echo "v2.0.0")
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME  ?= $(shell date -u '+%Y-%m-%d_%H:%M:%S' 2>/dev/null || echo "unknown")

# Go Compiler Settings
GO          ?= go
LDFLAGS     := -s -w -X main.version=$(VERSION)

# Detect Operating System
ifeq ($(OS),Windows_NT)
    DETECTED_OS := Windows
    BINARY_EXT  := .exe
    RM          := powershell -NoProfile -Command "Remove-Item -Recurse -Force -ErrorAction SilentlyContinue"
    MKDIR       := powershell -NoProfile -Command "New-Item -ItemType Directory -Force -Path"
    CP          := powershell -NoProfile -Command "Copy-Item -Force"
    DEFAULT_INSTALL_DIR := $(USERPROFILE)\.organice\bin
else
    DETECTED_OS := $(shell uname -s)
    BINARY_EXT  :=
    RM          := rm -rf
    MKDIR       := mkdir -p
    CP          := cp -f
    PREFIX      ?= $(HOME)/.local
    DEFAULT_INSTALL_DIR := $(PREFIX)/bin
endif

TARGET_BINARY  := $(BUILD_DIR)/$(APP_NAME)$(BINARY_EXT)
INSTALL_DIR    ?= $(DEFAULT_INSTALL_DIR)
INSTALLED_BIN  := $(INSTALL_DIR)/$(APP_NAME)$(BINARY_EXT)

.PHONY: all build install uninstall clean test vet fmt help run deps

# Default target
all: build

# ------------------------------------------------------------------------------
# Build Targets
# ------------------------------------------------------------------------------

## build: Compile the organice binary into bin/
build:
	@echo "==> Building $(APP_NAME) ($(VERSION)) for $(DETECTED_OS)..."
ifeq ($(OS),Windows_NT)
	@$(MKDIR) $(BUILD_DIR) >nul 2>&1 || exit 0
else
	@$(MKDIR) $(BUILD_DIR)
endif
	$(GO) build -ldflags "$(LDFLAGS)" -o $(TARGET_BINARY) $(CMD_DIR)
	@echo "==> Binary built: $(TARGET_BINARY)"

# ------------------------------------------------------------------------------
# Installation Targets
# ------------------------------------------------------------------------------

## install: Compile from source and install to PATH (OS-agnostic)
install: build
	@echo "==> Installing $(APP_NAME) to $(INSTALL_DIR)..."
ifeq ($(OS),Windows_NT)
	@$(MKDIR) "$(INSTALL_DIR)" >nul 2>&1 || exit 0
	@$(CP) "$(TARGET_BINARY)" "$(INSTALLED_BIN)"
	@powershell -NoProfile -ExecutionPolicy Bypass -Command "\
		$$instDir = '$(INSTALL_DIR)'.TrimEnd('\'); \
		$$userPath = [System.Environment]::GetEnvironmentVariable('Path', [System.EnvironmentVariableTarget]::User); \
		if (-not $$userPath) { $$userPath = '' }; \
		$$paths = ($$userPath -split ';') | Where-Object { $$_ } | ForEach-Object { $$_.TrimEnd('\') }; \
		if ($$paths -notcontains $$instDir) { \
			$$newPath = if ($$userPath) { \"$$userPath;$$instDir\" } else { $$instDir }; \
			[System.Environment]::SetEnvironmentVariable('Path', $$newPath, [System.EnvironmentVariableTarget]::User); \
			Write-Host '==> Added ' $$instDir ' to User PATH.' -ForegroundColor Green; \
		} else { \
			Write-Host '==> ' $$instDir ' is already in User PATH.' -ForegroundColor Cyan; \
		}"
else
	@$(MKDIR) "$(INSTALL_DIR)"
	@$(CP) "$(TARGET_BINARY)" "$(INSTALLED_BIN)"
	@chmod +x "$(INSTALLED_BIN)"
	@echo "==> Installed executable to $(INSTALLED_BIN)"
	@if ! echo "$$PATH" | grep -q "$(INSTALL_DIR)"; then \
		echo "==> Note: Make sure $(INSTALL_DIR) is in your PATH."; \
		echo "    Add this to your ~/.bashrc or ~/.zshrc:"; \
		echo "    export PATH=\"$(INSTALL_DIR):\$$PATH\""; \
	fi
endif
	@echo "==> Installation complete! Run 'organice --help' to get started."

## uninstall: Remove installed binary and remove from PATH
uninstall:
	@echo "==> Removing $(INSTALLED_BIN)..."
ifeq ($(OS),Windows_NT)
	@$(RM) "$(INSTALLED_BIN)"
	@powershell -NoProfile -ExecutionPolicy Bypass -Command "\
		$$instDir = '$(INSTALL_DIR)'.TrimEnd('\'); \
		$$userPath = [System.Environment]::GetEnvironmentVariable('Path', [System.EnvironmentVariableTarget]::User); \
		if ($$userPath) { \
			$$paths = ($$userPath -split ';') | Where-Object { $$_ -and $$_.TrimEnd('\') -ne $$instDir }; \
			$$newPath = $$paths -join ';'; \
			[System.Environment]::SetEnvironmentVariable('Path', $$newPath, [System.EnvironmentVariableTarget]::User); \
			Write-Host '==> Removed ' $$instDir ' from User PATH.' -ForegroundColor Green; \
		}"
else
	@$(RM) "$(INSTALLED_BIN)"
	@echo "==> Binary removed from $(INSTALL_DIR)."
endif

# ------------------------------------------------------------------------------
# Quality & Development Targets
# ------------------------------------------------------------------------------

## test: Run all automated unit tests
test:
	@echo "==> Running tests..."
	$(GO) test -v -race ./...

## vet: Run Go static analysis
vet:
	@echo "==> Running go vet..."
	$(GO) vet ./...

## fmt: Format all Go code
fmt:
	@echo "==> Formatting code..."
	$(GO) fmt ./...

## deps: Tidy and verify Go modules
deps:
	@echo "==> Tidying dependencies..."
	$(GO) mod tidy
	$(GO) mod verify

## run: Quick dry-run using local source
run: build
	$(TARGET_BINARY) run . --dry-run

## clean: Remove build artifacts and temporary files
clean:
	@echo "==> Cleaning build artifacts..."
	@$(RM) $(BUILD_DIR)
	@$(RM) organice organice.exe
	@echo "==> Cleaned."

# ------------------------------------------------------------------------------
# Help Target
# ------------------------------------------------------------------------------

## help: Display this help message
help:
	@echo "=================================================================="
	@echo "  ⚡ Organice Makefile - Commands & Options"
	@echo "=================================================================="
	@echo "  make build       - Build the binary into $(BUILD_DIR)/"
	@echo "  make install     - Build and install $(APP_NAME) to $(INSTALL_DIR) & PATH"
	@echo "  make uninstall   - Remove installed $(APP_NAME) and clean PATH"
	@echo "  make test        - Run test suite"
	@echo "  make vet         - Run static analysis"
	@echo "  make fmt         - Format source code"
	@echo "  make deps        - Download and tidy dependencies"
	@echo "  make run         - Build and run dry-run on current directory"
	@echo "  make clean       - Remove compiled binaries and build directory"
	@echo "  make help        - Show this help message"
	@echo ""
	@echo "Options:"
	@echo "  VERSION=vX.Y.Z   - Override build version string"
	@echo "  INSTALL_DIR=path - Override installation directory"
	@echo "=================================================================="
