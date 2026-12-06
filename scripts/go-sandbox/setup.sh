#!/usr/bin/env bash
# Installs a working Go toolchain in the Arena sandbox: the image ships none,
# dl.google.com is unreachable and proxy.golang.org drops module zips midway, so
# the toolchain comes from the go-bin wheel on PyPI and the modules that only
# live on golang.org / gopkg.in are repacked from their GitHub mirrors.
#
#   bash scripts/go-sandbox/setup.sh
#   source /tmp/gobin/env.sh
#
# Everything lands in /tmp, which a sandbox reset wipes. Re-running is safe: the
# downloaded toolchain and every proxy entry already present are kept.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
WHEEL="https://files.pythonhosted.org/packages/ed/d1/27aff47dacff1e8aff82a84a90ea61e56dc268117cad0a482cfb476f99af/go_bin-1.27.3-py3-none-manylinux_2_17_x86_64.whl"

if [ ! -x /tmp/gobin/go/bin/go ]; then
  echo "== toolchain: go-bin 1.27.3 wheel -> /tmp/gobin"
  mkdir -p /tmp/gobin
  curl -sSL --retry 3 -o /tmp/gobin/go.whl "$WHEEL"
  python3 -c "import zipfile; zipfile.ZipFile('/tmp/gobin/go.whl').extractall('/tmp/gobin')"
  rm -f /tmp/gobin/go.whl
  # The wheel stores the tool binaries without the execute bit.
  chmod -R u+x /tmp/gobin/go/bin /tmp/gobin/go/pkg/tool
else
  echo "== toolchain: already installed ($(/tmp/gobin/go/bin/go version))"
fi

echo "== module proxy: /tmp/goproxy (GitHub mirrors for golang.org / gopkg.in)"
GOPROXY_DIR=/tmp/goproxy python3 "$HERE/modules.py" install

cat > /tmp/gobin/env.sh <<'ENV'
export PATH=/tmp/gobin/go/bin:$PATH
export GOROOT=/tmp/gobin/go
export GOMODCACHE=/tmp/gomod      # keep the cache out of the workspace snapshot
export GOCACHE=/tmp/gocache
export GOPROXY="file:///tmp/goproxy,direct"
export GOSUMDB=off
export GONOSUMDB='*'
export GONOPROXY=none             # never set GOPRIVATE: it implies GONOPROXY=*
export GOFLAGS=-mod=mod
unset GOPRIVATE
ENV

echo "== ready:  source /tmp/gobin/env.sh"
