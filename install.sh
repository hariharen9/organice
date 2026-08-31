#!/usr/bin/env bash
# ==============================================================================
# Organice Unix / macOS Install Script
# Builds from source, installs to ~/.local/bin (or $PREFIX/bin), and configures PATH
# ==============================================================================

set -euo pipefail

# Text colors
CYAN='\033[0;36m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m'

echo -e "${CYAN}"
cat << 'EOF'
  ╔═══════════════════════════════════════════╗
  ║    ⚡  O R G A N I C E   I N S T A L L    ║
  ║      Smart File Organizer with AI         ║
  ╚═══════════════════════════════════════════╝
EOF
echo -e "${NC}"

# Check prerequisites
if ! command -v go &> /dev/null; then
    echo -e "${RED}[x] Go compiler ('go') not found in PATH.${NC}"
    echo -e "${YELLOW}[i] Please install Go (1.21 or later) from https://go.dev/dl/${NC}"
    exit 1
fi

GO_VERSION=$(go version)
echo -e "${GREEN}[+] Found Go: ${GO_VERSION}${NC}"

# Determine paths
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
BINARY_NAME="organice"
DEST_BIN="$INSTALL_DIR/$BINARY_NAME"

VERSION="${VERSION:-$(git -C "$SCRIPT_DIR" describe --tags --always 2>/dev/null || echo "v2.0.0")}"
echo -e "${CYAN}[i] Build Version: ${VERSION}${NC}"

# Build binary
echo -e "${CYAN}[i] Compiling from source...${NC}"
TEMP_BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "$TEMP_BUILD_DIR"' EXIT

LDFLAGS="-s -w -X main.version=${VERSION}"
(cd "$SCRIPT_DIR" && go build -ldflags "$LDFLAGS" -o "$TEMP_BUILD_DIR/$BINARY_NAME" ./cmd/organice)

# Install
mkdir -p "$INSTALL_DIR"
cp -f "$TEMP_BUILD_DIR/$BINARY_NAME" "$DEST_BIN"
chmod +x "$DEST_BIN"
echo -e "${GREEN}[+] Installed binary to: ${DEST_BIN}${NC}"

# Configure PATH
PATH_UPDATED=false
if ! echo ":$PATH:" | grep -q ":$INSTALL_DIR:"; then
    # Add to shell profile files
    SHELL_FILES=("$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.profile")
    EXPORT_LINE="export PATH=\"$INSTALL_DIR:\$PATH\""
    
    for RC in "${SHELL_FILES[@]}"; do
        if [ -f "$RC" ]; then
            if ! grep -q "$INSTALL_DIR" "$RC"; then
                echo -e "\n# Added by Organice Installer\n$EXPORT_LINE" >> "$RC"
                echo -e "${GREEN}[+] Added PATH to $RC${NC}"
                PATH_UPDATED=true
            fi
        fi
    done
    
    if [ "$PATH_UPDATED" = false ]; then
        echo -e "\n# Added by Organice Installer\n$EXPORT_LINE" >> "$HOME/.profile"
        echo -e "${GREEN}[+] Added PATH to $HOME/.profile${NC}"
        PATH_UPDATED=true
    fi
else
    echo -e "${CYAN}[i] $INSTALL_DIR is already in your PATH.${NC}"
fi

# Setup default config
CONFIG_DIR="$HOME/.config/organice"
CONFIG_FILE="$CONFIG_DIR/config.yaml"
EXAMPLE_FILE="$SCRIPT_DIR/.organice.yaml.example"

if [ ! -f "$CONFIG_FILE" ] && [ -f "$EXAMPLE_FILE" ]; then
    mkdir -p "$CONFIG_DIR"
    cp "$EXAMPLE_FILE" "$CONFIG_FILE"
    echo -e "${GREEN}[+] Created default config at: $CONFIG_FILE${NC}"
fi

# Verify
echo -e "${CYAN}[i] Verifying installation...${NC}"
VER_OUT=$("$DEST_BIN" --version)
echo -e "${GREEN}[+] Verified: ${VER_OUT}${NC}"

echo -e "${GREEN}"
cat << 'EOF'

  ✨ Installation Complete! ✨

  Run anywhere from your terminal:
    organice run ~/Downloads --dry-run
    organice run ~/Downloads --move
    organice sessions
    organice undo

EOF
echo -e "${NC}"

if [ "$PATH_UPDATED" = true ]; then
    echo -e "${YELLOW}[i] Run 'source ~/.bashrc' or 'source ~/.zshrc' (or restart your shell) to use organice in this session.${NC}"
fi
