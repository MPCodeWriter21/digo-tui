# Go in the Arena sandbox — install & use

The sandbox image might not ship **any Go toolchain**, and the usual ways of
getting one might be blocked:

| Route | Status |
| --- | --- |
| `apt-get install golang` / image package | not installed, no root package feed |
| `https://go.dev/dl/go*.tar.gz` | host not reachable |
| `proxy.golang.org` | metadata sometimes resolves, **module zips are cut off mid-stream (`EOF`)**, and the `direct` fallback needs `go.googlesource.com` / `golang.org`, both blocked |
| **`pypi.org` → `go-bin` wheel** | works — ships the same Go toolchain as a manylinux wheel |

The working recipe is therefore **toolchain from the PyPI wheel + a module proxy
built from GitHub mirrors** (github.com, codeload.github.com and api.github.com
are reachable). Both steps are scripted in `scripts/go-sandbox/`; setup takes
about a minute.

```bash
bash scripts/go-sandbox/setup.sh
bash scripts/go-sandbox/with-go.sh go build ./... && bash scripts/go-sandbox/with-go.sh make test
```

If those two lines work, everything else in this document works.

This is the sandbox companion to [AGENTS.md](../AGENTS.md). On a machine with
Docker but no Go, the `make go-*` targets in the Makefile remain the supported
route; this document covers the case where neither exists.

---

## 1. Install (once per sandbox)

```bash
bash scripts/go-sandbox/setup.sh   # toolchain + module proxy, ~1 min, all in /tmp
source /tmp/gobin/env.sh           # PATH, GOROOT, GOMODCACHE, GOPROXY…
go version                         # go version go1.27.3 linux/amd64
```

Everything lands in `/tmp`: the toolchain in `/tmp/gobin` (248 MB), the repacked
modules in `/tmp/goproxy` (51 MB), and the module and build caches in
`/tmp/gomod` and `/tmp/gocache`. A sandbox reset wipes `/tmp`, so **re-run
`setup.sh` at the start of a session** — it is idempotent and skips whatever is
already there.

Keep `GOMODCACHE` and `GOCACHE` under `/tmp`: the workspace snapshot ignores
`node_modules` but not these, and a warm cache is roughly 650 MB.

---

## 2. Daily use — always go through the wrapper

```bash
bash scripts/go-sandbox/with-go.sh go build ./...
bash scripts/go-sandbox/with-go.sh go vet ./...
bash scripts/go-sandbox/with-go.sh go test -count=1 ./...
bash scripts/go-sandbox/with-go.sh go test -race ./internal/handler/   # gcc is present
bash scripts/go-sandbox/with-go.sh gofmt -l .                          # no output = clean

bash scripts/go-sandbox/with-go.sh make test      # go test -race ./..., ~3.5 min
bash scripts/go-sandbox/with-go.sh make fmt
bash scripts/go-sandbox/with-go.sh make swagger   # needs swag on PATH, see §4
```

`make` targets run from the repository root (the wrapper detects `make` as the
first argument);. Override either with `WITHGO_DIR=…` or `REPO=…`.

The wrapper does three things: it sources `/tmp/gobin/env.sh`, changes into the
right directory, and **moves `backend/go.sum` aside for the run, restoring it on
exit** — including on failure or Ctrl-C.

### Why the `go.sum` dance

The modules that only exist on `golang.org/x/*` and `gopkg.in/*` are repacked
here from their GitHub mirrors. The source is fine but the hashes are not the
ones recorded in `go.sum`, so Go refuses with:

```text
verifying golang.org/x/crypto@v0.55.0: checksum mismatch
```

Only zips are rebuilt; `.mod` files come from the real repositories untouched.
Restoring `go.sum` is what keeps `git status` clean — **never commit a deleted
`go.sum`**, since CI verifies it. Check before every commit:

```bash
git status --short   # must not list backend/go.sum
```

To drive `go` by hand, source the environment and move the file yourself:

```bash
source /tmp/gobin/env.sh && cd backend
mv go.sum /tmp/go.sum.real
go test ./... ; mv /tmp/go.sum.real go.sum
```

---

## 3. Dependencies the proxy does not have yet

A build failing with `unrecognized import path "golang.org/x/..."` means the
module graph wants a `.mod` for a version the proxy lacks. Two cases:

```bash
# a) the graph only needs a go.mod (a transitive version that is never compiled):
#    let it add them until the build stops asking
bash scripts/go-sandbox/with-go.sh python3 scripts/go-sandbox/modules.py fix-graph -- go build ./...

# b) the package is actually compiled — repack its source, then rebuild
python3 scripts/go-sandbox/modules.py add golang.org/x/exp golang/exp v0.0.0-20240506185415-9bf2ced13842 9bf2ced13842
bash scripts/go-sandbox/with-go.sh go build ./...

python3 scripts/go-sandbox/modules.py list        # what the proxy already serves
```

`add` takes `<module path> <github owner/repo> <version> <git ref>`; append the
same tuple to `MODULES` in `modules.py` so a rebuild keeps it. If the module sits
on another vanity host (`sigs.k8s.io/...`, `k8s.io/...`), add its GitHub mirror
to the `REPOS` map as well.

---

## 4. Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `Get "https://go.dev/..."` / nothing to install | toolchain absent | `bash scripts/go-sandbox/setup.sh` |
| `permission denied` on `…/pkg/tool/linux_amd64/compile` | the wheel stores tools non-executable | `chmod -R u+x /tmp/gobin/go/bin /tmp/gobin/go/pkg/tool` |
| `Get "https://proxy.golang.org/...zip": EOF` | the proxy drops zip bodies | expected; the mirrors in `/tmp/goproxy` cover the gap |
| `unrecognized import path "golang.org/x/net"` | vanity host blocked | `modules.py fix-graph -- <command>`, or `add` when the source is needed |
| `unrecognized import path "sigs.k8s.io/yaml"` | vanity host blocked | add the mirror to `REPOS`, then `add` it |
| `go.mod file not in module root directory` | a nested module inside a repacked zip | already handled: `modules.py` drops nested-module subtrees |
| `checksum mismatch … go.sum` | repacked zips ≠ published hashes | run through `with-go.sh`, or move `go.sum` aside |
| `unrecognized import path … https fetch: … EOF` after `GOPRIVATE=*` | `GOPRIVATE` implies `GONOPROXY=*`, which bypasses the local proxy | unset it; `env.sh` already does |
| `rm: cannot remove …: Permission denied` deleting the module cache | module directories are read-only | `chmod -R u+w /tmp/gomod && rm -rf /tmp/gomod` |
| the first build takes ~2 min | compiling the whole tree against a cold cache | later runs take seconds; `go test ./internal/handler/` is the fast loop |

---

## 5. What this does *not* replace

- **`golangci-lint`** — not bundled, and building it pulls its own module graph.
  CI runs v2.11.4; locally stick to `gofmt -l`, `go vet ./...` and the tests.
- **`go.sum` verification** — bypassed locally by design; CI stays the authority
  on module integrity.
- **Postgres/Redis-dependent tests** — the suite runs without them (integration
  tests are guarded), but nothing here starts the compose stack.

Everything else the backend CI does — build, vet, the full `go test ./...`
(33 packages), `-race`, swagger annotations and the spec diff — is reproducible
in this sandbox.

---

## 6. Files

```text
scripts/go-sandbox/
├── setup.sh      # toolchain from the go-bin wheel + module proxy build
├── modules.py    # module mirrors: install | add | modonly | fix-graph | list
└── with-go.sh    # run a go command with go.sum safely moved aside

/tmp (wiped by a sandbox reset)
├── gobin/go       # the toolchain (+ env.sh written by setup.sh)
├── goproxy/       # repacked modules, served as file:///tmp/goproxy
├── gomod/         # GOMODCACHE
└── gocache/       # GOCACHE
```

Measured in this sandbox: setup ≈ 60 s, `go build ./...` ≈ 2 min cold / 5 s warm,
`go test ./...` ≈ 25–40 s warm, `make test` (`-race`) ≈ 3.5 min, `/tmp` footprint
≈ 950 MB with a warm build cache.
