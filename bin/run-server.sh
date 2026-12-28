#!/bin/sh
# Launch the SAM.gov opportunity scanner MCP server (stdio).
# Uses $SAMGOV_SCANNER_PYTHON when set, otherwise python3 from PATH.
# From an installed environment, `axiovex-opportunity-scanner` does the same.
set -eu
PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
export PYTHONPATH="$PROJECT_DIR/src${PYTHONPATH:+:$PYTHONPATH}"
exec "${SAMGOV_SCANNER_PYTHON:-python3}" -m samgov_scanner.server
