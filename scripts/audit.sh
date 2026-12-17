#!/bin/sh
# Run the static audit gate: staticcheck, govulncheck, an informational
# deadcode report and the frontend oxlint check. docx/, pdfgen/ and vips/
# are intentionally outside this gate because they are maintained as
# independent libraries.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"

missing=0
for tool in staticcheck govulncheck; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "audit: missing required tool: $tool" >&2
    missing=1
  fi
done

if [ "$missing" -ne 0 ]; then
  cat >&2 <<'EOF'
audit: install the audit tools with:
  go install honnef.co/go/tools/cmd/staticcheck@latest
  go install golang.org/x/vuln/cmd/govulncheck@latest
  go install golang.org/x/tools/cmd/deadcode@latest
EOF
  exit 1
fi

echo "==> staticcheck ./cmd/... ./internal/... ./scripts/..."
staticcheck ./cmd/... ./internal/... ./scripts/...

echo "==> govulncheck ./..."
govulncheck ./...

if command -v deadcode >/dev/null 2>&1; then
  echo "==> deadcode (informational: RTA reports interface implementations and test seams as unreachable)"
  deadcode -test -filter '^(fileforge-desktop/(internal|cmd|scripts)(/|$)|fileforge-desktop$)' . ./cmd/fileforge-cli || true
else
  echo "==> deadcode: skipped (not found on PATH)"
fi

echo "==> frontend lint"
(cd frontend && npm run lint)

echo "audit: all checks passed"
