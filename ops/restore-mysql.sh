#!/usr/bin/env bash
set -euo pipefail
if [[ "${RESTORE_CONFIRM:-}" != "restore-clouddrive" || $# -ne 1 ]]; then
  echo "Set RESTORE_CONFIRM=restore-clouddrive and pass one backup file." >&2
  exit 1
fi
: "${MYSQL_HOST:?Set MYSQL_HOST}"
: "${MYSQL_USER:?Set MYSQL_USER}"
gzip -t -- "$1"
# MYSQL_PWD is provided through the environment by the operator.
gzip -dc -- "$1" | mysql --host="$MYSQL_HOST" --user="$MYSQL_USER" clouddrive
