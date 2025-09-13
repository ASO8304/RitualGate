#!/bin/bash
set -euo pipefail

# --- Config (edit if needed) ---
USERNAME="aso"
STEP1="/home/aso/run_script_test.sh"
TRIGGER_FILE="/tmp/alice_trigger.txt"
STEP3="/tmp/alice_step2"

# Small sleeps between steps (must be < max_delay in users.yaml)
SLEEP_AFTER_STEP1=5
SLEEP_AFTER_TRIGGER=5

# --- Helper: ensure files exist and are owned by USERNAME ---
ensure_file() {
  local path="$1"
  local content="$2"
  if [ ! -f "$path" ]; then
    echo "[setup] creating $path"
    printf '%s\n' "$content" > "$path"
    chmod 755 "$path"
    chown "$USERNAME":"$USERNAME" "$path" 2>/dev/null || true
  else
    echo "[setup] $path already exists"
    chmod 755 "$path" 2>/dev/null || true
  fi
}

# Create step1 script (simple demo script)
ensure_file "$STEP1" '#!/bin/bash
echo "[run_script_test] running at $(date)" >> /tmp/run_script_test.log
'

# Create step3 script
ensure_file "$STEP3" '#!/bin/bash
echo "[alice_step2] running at $(date)" >> /tmp/run_script_test.log
'

# remove any existing trigger file to start fresh
if [ -f "$TRIGGER_FILE" ]; then
  echo "[setup] removing existing trigger file $TRIGGER_FILE"
  rm -f "$TRIGGER_FILE"
fi

# --- Optional: ensure audit rule exists (so auditd logs exec of STEP1 & STEP3)
# Requires root. Uncomment and run as root if you haven't added an audit rule:
# sudo auditctl -a always,exit -F path=/home/aso/run_script_test.sh -F perm=x -k test_exec
# sudo auditctl -a always,exit -F path=/tmp/alice_step2 -F perm=x -k test_exec

# --- Execute the sequence ---

echo "[trigger] Step 1: executing $STEP1"
# run as the current user (should be 'aso')
"$STEP1" &   # run it; background or foreground is fine; keep simple
wait $! || true
echo "[trigger] slept $SLEEP_AFTER_STEP1 s"
sleep "$SLEEP_AFTER_STEP1"

echo "[trigger] Step 2: creating trigger file $TRIGGER_FILE"
echo "triggered at $(date)" > "$TRIGGER_FILE"
chown "$USERNAME":"$USERNAME" "$TRIGGER_FILE" 2>/dev/null || true
echo "[trigger] slept $SLEEP_AFTER_TRIGGER s"
sleep "$SLEEP_AFTER_TRIGGER"

echo "[trigger] Step 3: executing $STEP3"
"$STEP3" &
wait $! || true

echo "[trigger] sequence complete at $(date)"
