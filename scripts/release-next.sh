#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFEST="${REPO_DIR}/.github/release-train.json"
LOG_DIR="${HOME}/.goovie"
LOG_FILE="${LOG_DIR}/release-train.log"
STAMP_FILE="${LOG_DIR}/last_release_epoch"
MIN_INTERVAL_SECS=518400 # 6 days cooldown prevents double-shipping in the same week

MODE="status"
FORCE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --status)  MODE="status" ;;
    --dry-run) MODE="dry-run" ;;
    --execute) MODE="execute" ;;
    --force)   FORCE=1 ;;
    -h|--help)
      echo "Usage: $0 [--status | --dry-run | --execute] [--force]"
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 2
      ;;
  esac
  shift
done

mkdir -p "$LOG_DIR"
log() {
  local line
  line="[$(date -Iseconds)] $*"
  echo "$line"
  echo "$line" >> "$LOG_FILE"
}

if [ ! -f "$MANIFEST" ]; then
  echo "Release train manifest not found: $MANIFEST" >&2
  exit 1
fi

cd "$REPO_DIR"

# Parse manifest entries using python3 stdlib (no jq dependency)
PARSED_MANIFEST="$(python3 -c '
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    for item in json.load(f):
        print(item["tag"] + "\t" + item["branch"] + "\t" + item["title"])
' "$MANIFEST")"
mapfile -t ENTRIES <<< "$PARSED_MANIFEST"

NEXT_TAG=""
NEXT_BRANCH=""
NEXT_TITLE=""

if [ "$MODE" = "status" ]; then
  echo "Goovie Release Train Status:"
  for row in "${ENTRIES[@]}"; do
    IFS=$'\t' read -r tag branch title <<< "$row"
    if git rev-parse -q --verify "refs/tags/${tag}" >/dev/null 2>&1; then
      printf "  [RELEASED] %-8s  %-28s  %s\n" "$tag" "$branch" "$title"
    else
      if [ -z "$NEXT_TAG" ]; then
        NEXT_TAG="$tag"
        printf "  [  NEXT  ] %-8s  %-28s  %s\n" "$tag" "$branch" "$title"
      else
        printf "  [ QUEUED ] %-8s  %-28s  %s\n" "$tag" "$branch" "$title"
      fi
    fi
  done
  exit 0
fi

for row in "${ENTRIES[@]}"; do
  IFS=$'\t' read -r tag branch title <<< "$row"
  if ! git rev-parse -q --verify "refs/tags/${tag}" >/dev/null 2>&1; then
    NEXT_TAG="$tag"
    NEXT_BRANCH="$branch"
    NEXT_TITLE="$title"
    break
  fi
done

if [ -z "$NEXT_TAG" ]; then
  log "All releases in ${MANIFEST} have already been published. Nothing to do."
  exit 0
fi

if ! git rev-parse -q --verify "refs/heads/${NEXT_BRANCH}" >/dev/null 2>&1; then
  log "ERROR: local branch '${NEXT_BRANCH}' not found for ${NEXT_TAG}."
  exit 1
fi

if [ "$MODE" = "dry-run" ]; then
  log "[DRY-RUN] Next release: ${NEXT_TAG} from branch '${NEXT_BRANCH}' (${NEXT_TITLE})"
  log "[DRY-RUN] Commits to merge into main:"
  git log --oneline "main..${NEXT_BRANCH}"
  exit 0
fi

# --execute mode
if [ "$FORCE" -ne 1 ] && [ -f "$STAMP_FILE" ]; then
  LAST_EPOCH="$(cat "$STAMP_FILE" 2>/dev/null || echo 0)"
  NOW_EPOCH="$(date +%s)"
  ELAPSED=$((NOW_EPOCH - LAST_EPOCH))
  if [ "$ELAPSED" -lt "$MIN_INTERVAL_SECS" ]; then
    REMAINING_HOURS=$(( (MIN_INTERVAL_SECS - ELAPSED) / 3600 ))
    log "Cooldown active (${REMAINING_HOURS}h remaining in 6-day weekly cadence). Skipping ${NEXT_TAG} until next scheduled week (use --force to override)."
    exit 0
  fi
fi

log "Starting release ${NEXT_TAG} from '${NEXT_BRANCH}' (${NEXT_TITLE})..."

# Check if tag already exists on origin to remain idempotent
if git ls-remote --tags origin "refs/tags/${NEXT_TAG}" | grep -q "${NEXT_TAG}"; then
  log "Tag ${NEXT_TAG} already exists on origin; fetching tags and skipping."
  git fetch origin --tags
  exit 0
fi

CURRENT_BRANCH="$(git symbolic-ref --short HEAD 2>/dev/null || echo "")"
TMP_WT=""
WORK_DIR="$REPO_DIR"

cleanup() {
  if [ -n "$TMP_WT" ] && [ -d "$TMP_WT" ]; then
    git -C "$REPO_DIR" worktree remove --force "$TMP_WT" >/dev/null 2>&1 || rm -rf "$TMP_WT"
  fi
}
trap cleanup EXIT

if [ "$CURRENT_BRANCH" = "main" ]; then
  if [ -n "$(git status --porcelain)" ]; then
    log "ERROR: 'main' is checked out with uncommitted changes; skipping release."
    exit 1
  fi
else
  # Use an isolated temporary worktree on 'main' so the user's active branch/WIP is never touched
  TMP_WT="$(mktemp -d "${TMPDIR:-/tmp}/goovie-release-wt-XXXXXX")"
  rmdir "$TMP_WT"
  git worktree add "$TMP_WT" main
  WORK_DIR="$TMP_WT"
fi

(
  cd "$WORK_DIR"
  git merge --no-ff "$NEXT_BRANCH" -m "release(${NEXT_TAG}): ${NEXT_TITLE}"
  log "Running pre-release verification gate (go test -race & go vet)..."
  go test -race -count=1 -timeout 90s ./cmd/... ./internal/...
  go vet ./...
  git tag -a "$NEXT_TAG" -m "Release ${NEXT_TAG}: ${NEXT_TITLE}"
  log "Pushing main and tag ${NEXT_TAG} to origin..."
  git push origin main "$NEXT_TAG"
)

date +%s > "$STAMP_FILE"
log "SUCCESS: Released ${NEXT_TAG} (${NEXT_TITLE}). GitHub Actions release.yml triggered."
