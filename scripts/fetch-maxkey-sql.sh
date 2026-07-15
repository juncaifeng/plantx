#!/usr/bin/env bash
# 下载 MaxKey 建库 SQL 到 maxkey/mysql/docker-entrypoint-initdb.d，
# 供 maxkey-mysql 首次启动时自动建库建表。
#
# 用法：
#   bash scripts/fetch-maxkey-sql.sh
#   MAXKEY_SQL_VERSION=v4.1.11 bash scripts/fetch-maxkey-sql.sh
#
# 获取顺序：curl 多源（GitHub raw → jsdelivr → gitee raw）→ gitee git sparse clone 兜底。
# gitee sparse clone 是国内网络最可靠的兜底（gitee raw 时常 403，但 git 协议可达）。
set -uo pipefail

VERSION="${MAXKEY_SQL_VERSION:-v4.1.11}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEST="$SCRIPT_DIR/../deployments/docker-compose/maxkey/mysql/docker-entrypoint-initdb.d"
mkdir -p "$DEST"

CURL_SOURCES=(
  "https://raw.githubusercontent.com/dromara/MaxKey/main/sql/${VERSION}"
  "https://cdn.jsdelivr.net/gh/dromara/MaxKey@main/sql/${VERSION}"
  "https://gitee.com/dromara/MaxKey/raw/main/sql/${VERSION}"
)

fetch_curl() {
  local f="$1"
  for base in "${CURL_SOURCES[@]}"; do
    if curl -fsSL --max-time 60 "${base}/${f}" -o "${DEST}/${f}.tmp"; then
      mv "${DEST}/${f}.tmp" "${DEST}/${f}"
      echo "fetched ${f} via ${base} ($(wc -c < "${DEST}/${f}") bytes)"
      return 0
    fi
    rm -f "${DEST}/${f}.tmp"
  done
  return 1
}

fetch_gitee_clone() {
  local tmp
  tmp="$(mktemp -d)"
  if git clone --depth 1 --sparse https://gitee.com/dromara/MaxKey.git "$tmp/mk" 2>/dev/null &&
     (cd "$tmp/mk" && git sparse-checkout set sql 2>/dev/null) &&
     [ -f "$tmp/mk/sql/${VERSION}/maxkey.sql" ]; then
    cp "$tmp/mk/sql/${VERSION}/"*.sql "$DEST/"
    rm -rf "$tmp"
    echo "fetched sql/${VERSION}/*.sql via gitee sparse clone"
    return 0
  fi
  rm -rf "$tmp"
  return 1
}

fetched=0
for f in maxkey.sql maxkey_data.sql; do
  if fetch_curl "$f"; then
    fetched=$((fetched + 1))
  else
    echo "skip ${f} (no curl mirror)"
  fi
done

if [ "$fetched" -eq 0 ]; then
  echo "curl mirrors exhausted, falling back to gitee sparse clone..."
  if fetch_gitee_clone; then
    fetched=1
  fi
fi

if [ "$fetched" -eq 0 ]; then
  echo "ERROR: could not download MaxKey SQL from any source." >&2
  echo "       Manually obtain sql/${VERSION}/maxkey.sql from" >&2
  echo "       https://github.com/dromara/MaxKey/tree/main/sql" >&2
  echo "       into ${DEST}" >&2
  exit 1
fi
echo "done. SQL ready in ${DEST}"
