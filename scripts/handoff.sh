#!/usr/bin/env bash
set -euo pipefail

# QueryForge Interactive Terminal Handoff Runner
# Strictly interactive (TTY-only): NEVER runs headless, via cron, or in background.

if [[ ! -t 0 || ! -t 1 ]]; then
  echo "ERROR: scripts/handoff.sh must be run interactively inside a terminal (TTY)." >&2
  echo "Headless / cron invocation of personal LLM subscriptions is strictly disabled." >&2
  exit 1
fi

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

export PATH="/home/orca/.local/bin:$PATH"
if [[ -f ".env" ]]; then
  set -a
  # shellcheck disable=SC1091
  source ".env"
  set +a
fi

TOOL="claude"
STEP=""
JOB_ID=""
WORK_DIR="./handoff"
API_PROVIDER=""
API_MODEL=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tool)
      TOOL="$2"; shift 2 ;;
    --step)
      STEP="$2"; shift 2 ;;
    --job)
      JOB_ID="$2"; shift 2 ;;
    --dir)
      WORK_DIR="$2"; shift 2 ;;
    --provider)
      API_PROVIDER="$2"; shift 2 ;;
    --model)
      API_MODEL="$2"; shift 2 ;;
    -h|--help)
      cat <<'EOF'
QueryForge Interactive Handoff Runner (TTY-only, zero headless automation)

Usage:
  ./scripts/handoff.sh [options]

Options:
  --tool <claude|codex|gemini|manual|api>   Appointed local interactive LLM tool (default: claude)
  --step <step>                             Filter pending jobs by step (query_mapping|scoring_classifiers|research|draft|qa)
  --job <uuid>                              Export and run a specific handoff job UUID
  --dir <path>                              Local handoff workspace dir (default: ./handoff)
  --provider <anthropic|openai|gemini>      API provider when --tool api is used (requires API key)
  --model <name>                            Optional model override when --tool api is used
EOF
      exit 0 ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1 ;;
  esac
done

# Build ./bin/handoff if missing or outdated
if [[ ! -x "./bin/handoff" ]]; then
  echo "Building ./bin/handoff..."
  go build -o ./bin/handoff ./cmd/handoff
fi

# Step 1: Export pending prompt pack(s) to files
EXPORT_ARGS=(export --dir "$WORK_DIR")
[[ -n "$STEP" ]] && EXPORT_ARGS+=(--step "$STEP")
[[ -n "$JOB_ID" ]] && EXPORT_ARGS+=(--job "$JOB_ID")

mapfile -t EXPORT_LINES < <(./bin/handoff "${EXPORT_ARGS[@]}" | grep '^EXPORTED' || true)

if [[ "${#EXPORT_LINES[@]}" -eq 0 ]]; then
  echo "No pending handoff jobs found. Create one in QueryForge Studio (/admin/handoff) first."
  exit 0
fi

echo ""
echo "=== Exported Prompt Pack(s) ==="
for i in "${!EXPORT_LINES[@]}"; do
  IFS=$'\t' read -r _ jid jstep pfile ofile <<< "${EXPORT_LINES[$i]}"
  printf "  [%d] %-20s  job=%s\n      prompt: %s\n      output: %s\n" "$((i+1))" "$jstep" "$jid" "$pfile" "$ofile"
done

CHOICE=1
if [[ "${#EXPORT_LINES[@]}" -gt 1 ]]; then
  echo ""
  read -r -p "Select job number to run interactively [1-${#EXPORT_LINES[@]}] (default 1): " USER_CHOICE
  if [[ -n "$USER_CHOICE" ]]; then
    CHOICE="$USER_CHOICE"
  fi
fi

IDX=$((CHOICE - 1))
if [[ "$IDX" -lt 0 || "$IDX" -ge "${#EXPORT_LINES[@]}" ]]; then
  echo "Invalid selection: $CHOICE" >&2
  exit 1
fi

IFS=$'\t' read -r _ SEL_JOB_ID SEL_STEP PROMPT_FILE OUTPUT_FILE <<< "${EXPORT_LINES[$IDX]}"

echo ""
echo "Selected job : $SEL_JOB_ID ($SEL_STEP)"
echo "Prompt file  : $PROMPT_FILE"
echo "Output file  : $OUTPUT_FILE"
echo "Tool mode    : $TOOL"
echo ""

INSTRUCTION="Read the prompt pack at ${PROMPT_FILE} completely, follow every rule and schema requirement inside it, and write ONLY the required output (no extra commentary) directly to ${OUTPUT_FILE}."

# Step 2: Launch appointed interactive LLM tool in attached terminal (NEVER headless)
case "$TOOL" in
  claude)
    if ! command -v claude >/dev/null 2>&1; then
      echo "ERROR: 'claude' CLI not found in PATH. Use --tool codex|gemini|manual|api." >&2
      exit 1
    fi
    echo "Launching interactive Claude Code session... Exit the session once ${OUTPUT_FILE} is written."
    claude "$INSTRUCTION"
    ;;
  codex)
    if ! command -v codex >/dev/null 2>&1; then
      echo "ERROR: 'codex' CLI not found in PATH. Use --tool claude|gemini|manual|api." >&2
      exit 1
    fi
    echo "Launching interactive Codex session... Exit the session once ${OUTPUT_FILE} is written."
    codex "$INSTRUCTION"
    ;;
  gemini)
    if ! command -v gemini >/dev/null 2>&1; then
      echo "ERROR: 'gemini' CLI not found in PATH. Use --tool claude|codex|manual|api." >&2
      exit 1
    fi
    echo "Launching interactive Gemini CLI session... Exit the session once ${OUTPUT_FILE} is written."
    gemini -i "$INSTRUCTION"
    ;;
  manual)
    echo "Open or copy this prompt file into your chat app:"
    echo "  $PROMPT_FILE"
    echo ""
    echo "Save the model's response to:"
    echo "  $OUTPUT_FILE"
    echo ""
    read -r -p "Press Enter once ${OUTPUT_FILE} has been saved..." _
    ;;
  api)
    if [[ -z "$API_PROVIDER" ]]; then
      echo "ERROR: --provider anthropic|openai|gemini is required with --tool api." >&2
      exit 1
    fi
    API_ARGS=(run-api --job "$SEL_JOB_ID" --provider "$API_PROVIDER" --dir "$WORK_DIR")
    [[ -n "$API_MODEL" ]] && API_ARGS+=(--model "$API_MODEL")
    ./bin/handoff "${API_ARGS[@]}"
    ;;
  *)
    echo "ERROR: unsupported --tool '$TOOL' (use claude|codex|gemini|manual|api)" >&2
    exit 1
    ;;
esac

# Step 3: Validate & Import output file into PostgreSQL
echo ""
if [[ ! -f "$OUTPUT_FILE" ]]; then
  echo "Output file not found yet: $OUTPUT_FILE"
  echo "Once it is written, import it with:"
  echo "  ./bin/handoff import --dir $WORK_DIR --file $OUTPUT_FILE"
  exit 1
fi

echo "=== Validating & Importing Output File into PostgreSQL ==="
./bin/handoff import --dir "$WORK_DIR" --file "$OUTPUT_FILE"
