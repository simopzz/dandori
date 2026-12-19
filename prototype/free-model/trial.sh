#!/usr/bin/env bash
# trial.sh <model> <max requests> <cases regexp>
cd /home/simopzz/dev/personal/dandori/.claude/worktrees/free-model
export TRIAL_OUT=/tmp/claude-1000/s/157206826062/scratchpad/trial TRIAL_MODEL=$1 TRIAL_REQUESTS=$2
OPENROUTER_API_KEY=$(sed -n 's/^OPENROUTER_API_KEY=//p' /home/simopzz/dev/personal/dandori/.env | tr -d "\"' ")
export OPENROUTER_API_KEY
log=$TRIAL_OUT/$(echo "$1-$3" | tr -c 'a-zA-Z0-9\n' _).log
go test -tags freetrial -count=1 -timeout 50m -run "TestFreeModel/($3)\$" -v ./internal/app/freetrial > "$log" 2>&1
grep -aE "^$1|^ok|^FAIL|--- FAIL|trial_test.go" "$log" | cut -c1-500
curl -sS -H "Authorization: Bearer $OPENROUTER_API_KEY" https://openrouter.ai/api/v1/key | jq -c '.data|{usage,free_model_daily_requests}'
