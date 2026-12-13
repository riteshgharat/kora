#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if ! command -v go >/dev/null 2>&1; then
  echo "[varena error] Go 1.22+ is required. Install Go from https://go.dev/dl/ and retry." >&2
  exit 1
fi

echo "[varena] Installing CLI globally..."
go mod tidy
go install -ldflags="-s -w" .

GOBIN_DIR="$(go env GOBIN)"
if [ -z "$GOBIN_DIR" ]; then
  GOBIN_DIR="$(go env GOPATH)/bin"
fi

# Ensure GOBIN_DIR is on PATH for current session and future shells
case ":$PATH:" in
  *":$GOBIN_DIR:"*) ;;
  *)
    export PATH="$GOBIN_DIR:$PATH"
    EXPORT_LINE="export PATH=\"$GOBIN_DIR:\$PATH\""

    # Add to whichever shell profiles exist (or ~/.profile as fallback)
    ADDED=0
    for RC in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile" "$HOME/.profile"; do
      if [ -f "$RC" ]; then
        if ! grep -Fq "$GOBIN_DIR" "$RC" 2>/dev/null; then
          printf '\n# Added by varena setup\n%s\n' "$EXPORT_LINE" >> "$RC"
          echo "[OK] Added $GOBIN_DIR to PATH in $RC"
        fi
        ADDED=1
      fi
    done

    if [ "$ADDED" -eq 0 ]; then
      printf '\n# Added by varena setup\n%s\n' "$EXPORT_LINE" >> "$HOME/.profile"
      echo "[OK] Added $GOBIN_DIR to PATH in $HOME/.profile"
    fi

    # Support Fish shell if configured
    FISH_CFG="$HOME/.config/fish/config.fish"
    if [ -f "$FISH_CFG" ] && ! grep -Fq "$GOBIN_DIR" "$FISH_CFG" 2>/dev/null; then
      printf '\n# Added by varena setup\nfish_add_path "%s"\n' "$GOBIN_DIR" >> "$FISH_CFG"
      echo "[OK] Added $GOBIN_DIR to PATH in $FISH_CFG"
    fi
    ;;
esac

VARENA_BIN="$(command -v varena || echo "$GOBIN_DIR/varena")"
if [ -x "$VARENA_BIN" ]; then
  echo "[varena] Syncing skills & personas to ~/.varena/vault/..."
  "$VARENA_BIN" setup --vault-only
fi
echo "[OK] varena installed at: $VARENA_BIN"
echo "Optional: run 'varena setup --global --set rit=YourName,...' (or '/varena setup-global' in chat) to customize your agent roster across all projects."
echo "Run 'varena init' inside any project to scaffold .varena/, docs/, vdocs/, and local rules."
