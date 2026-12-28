#!/usr/bin/env bash
# Install or uninstall the azdomcp agent skill for Claude Code, Codex and Antigravity.
#
# Installs a symlink to skills/azdomcp in this repo, so edits and `git pull` take effect
# without reinstalling. Uninstall removes only that symlink. Anything else found at the
# destination is left alone and reported.
set -euo pipefail

SKILL=azdomcp
AGENTS="claude codex antigravity"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
SRC="$ROOT/skills/$SKILL"

usage() {
  cat <<USAGE
Usage: scripts/skill.sh <install|uninstall|status> [all | claude codex antigravity ...]

No agent means all.

  scripts/skill.sh install                # all three
  scripts/skill.sh install claude         # one
  scripts/skill.sh uninstall codex claude # several
  scripts/skill.sh status
USAGE
}

skills_dir() {
  case "$1" in
    claude) echo "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/skills" ;;
    # Not ~/.agents/skills: Antigravity reads that too, so per-agent installs would leak.
    codex) echo "${CODEX_HOME:-$HOME/.codex}/skills" ;;
    antigravity) echo "$HOME/.gemini/config/skills" ;;
  esac
}

# Prints: missing | installed | foreign
state() {
  if [ -L "$1" ] && [ "$(readlink "$1")" = "$SRC" ]; then echo installed
  elif [ -e "$1" ] || [ -L "$1" ]; then echo foreign
  else echo missing
  fi
}

say() { printf '%-12s %s\n' "$1" "$2"; }

run() {
  local action=$1 agent=$2 dest st
  dest="$(skills_dir "$agent")/$SKILL"
  st="$(state "$dest")"
  case "$action:$st" in
    status:foreign) say "$agent" "not from this repo: $dest" ;;
    status:*) say "$agent" "$st: $dest" ;;
    *:foreign)
      say "$agent" "SKIPPED, not a link to this repo: $dest" >&2
      return 1 ;;
    install:installed) say "$agent" "already installed: $dest" ;;
    install:missing)
      mkdir -p "$(dirname "$dest")" && ln -s "$SRC" "$dest" || return 1
      say "$agent" "installed: $dest" ;;
    uninstall:missing) say "$agent" "not installed" ;;
    uninstall:installed)
      rm "$dest" || return 1
      say "$agent" "uninstalled: $dest" ;;
  esac
}

action="${1:-}"
case "$action" in
  install | uninstall | status) shift ;;
  -h | --help | help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

# Validate every name before changing anything.
targets=""
[ $# -gt 0 ] || set -- all
for a in "$@"; do
  case "$a" in
    all) targets="$AGENTS"; break ;;
    claude | codex | antigravity) case " $targets " in *" $a "*) ;; *) targets="$targets $a" ;; esac ;;
    *) echo "unknown agent: $a" >&2; usage >&2; exit 2 ;;
  esac
done

[ "$action" != install ] || [ -f "$SRC/SKILL.md" ] || { echo "missing $SRC/SKILL.md" >&2; exit 1; }

rc=0
for a in $targets; do run "$action" "$a" || rc=1; done
exit $rc
