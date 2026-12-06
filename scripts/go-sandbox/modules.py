#!/usr/bin/env python3
"""Builds the file:// module proxy the sandbox Go build needs.

The sandbox can reach github.com, codeload.github.com, api.github.com,
registry.npmjs.org, pypi.org and files.pythonhosted.org. proxy.golang.org hands
out .mod metadata and then drops the .zip body (EOF), and the vanity hosts
golang.org / gopkg.in are blocked outright, so every module that lives there is
repacked here from its GitHub mirror and served from a local file:// proxy.

    python3 modules.py install                         # rebuild everything missing
    python3 modules.py add golang.org/x/exp golang/exp v0.0.0-20240506185415-9bf2ced13842 9bf2ced13842
    python3 modules.py list
"""
import io
import re
import subprocess
import json
import os
import sys
import tarfile
import urllib.request
import zipfile

ROOT = os.environ.get("GOPROXY_DIR", "/tmp/goproxy")

# (module path, github owner/repo, version, git ref)
MODULES = [
    ("golang.org/x/crypto", "golang/crypto", "v0.55.0", "v0.55.0"),
    ("golang.org/x/mod", "golang/mod", "v0.38.0", "v0.38.0"),
    ("golang.org/x/net", "golang/net", "v0.58.0", "v0.58.0"),
    ("golang.org/x/sync", "golang/sync", "v0.22.0", "v0.22.0"),
    ("golang.org/x/text", "golang/text", "v0.41.0", "v0.41.0"),
    ("golang.org/x/tools", "golang/tools", "v0.48.0", "v0.48.0"),
    ("gopkg.in/yaml.v2", "go-yaml/yaml", "v2.4.0", "v2.4.0"),
    ("gopkg.in/yaml.v3", "go-yaml/yaml", "v3.0.0-20200615113413-eeeca48fe776", "eeeca48fe776"),
    ("gopkg.in/check.v1", "go-check/check", "v1.0.0-20200227125254-8fa46927fb4f", "8fa46927fb4f"),
    # Only the swag CLI needs this one (docs generation), not the server build.
    ("sigs.k8s.io/yaml", "kubernetes-sigs/yaml", "v1.3.0", "v1.3.0"),
]


def build(module, repo, version, ref, force=False):
    out = os.path.join(ROOT, module, "@v")
    os.makedirs(out, exist_ok=True)
    zpath = os.path.join(out, f"{version}.zip")
    if os.path.exists(zpath) and not force:
        print(f"  = {module} {version}")
        return

    url = f"https://codeload.github.com/{repo}/tar.gz/{ref}"
    data = urllib.request.urlopen(url, timeout=300).read()
    tf = tarfile.open(fileobj=io.BytesIO(data), mode="r:gz")
    members = [m for m in tf.getmembers() if m.isfile()]
    top = members[0].name.split("/")[0]

    files = {}
    for m in members:
        rel = m.name[len(top) + 1:]
        if not rel or rel.startswith("."):
            continue
        files[rel] = m

    # A module zip may not contain a nested module's go.mod ("go.mod file not
    # in module root directory"), so every subtree with its own go.mod is
    # dropped: x/crypto ships _asm and x509roots/fallback, x/tools ships gopls.
    nested = {os.path.dirname(r) for r in files if r.endswith("go.mod") and os.path.dirname(r)}

    def nested_file(rel):
        return any(rel == p or rel.startswith(p + "/") for p in nested)

    gomod = None
    tmp = zpath + ".tmp"
    with zipfile.ZipFile(tmp, "w", zipfile.ZIP_DEFLATED) as zf:
        for rel, member in files.items():
            if nested_file(rel):
                continue
            info = zipfile.ZipInfo(f"{module}@{version}/{rel}", date_time=(2020, 1, 1, 0, 0, 0))
            info.external_attr = 0o644 << 16
            content = tf.extractfile(member).read()
            zf.writestr(info, content)
            if rel == "go.mod":
                gomod = content
    os.replace(tmp, zpath)

    if gomod is None:
        gomod = f"module {module}\n".encode()
    with open(os.path.join(out, f"{version}.mod"), "wb") as fh:
        fh.write(gomod)
    with open(os.path.join(out, f"{version}.info"), "w") as fh:
        json.dump({"Version": version, "Time": "2026-10-01T00:00:00Z"}, fh)
    with open(os.path.join(out, "list"), "a") as fh:
        fh.write(version + "\n")
    size = os.path.getsize(zpath) / 1e6
    print(f"  + {module} {version} ({size:.1f} MB, {len(nested)} nested module(s) dropped)")


def _ref_for(version):
    """Git ref for a version: the tag itself, or the commit of a pseudo-version."""
    if "-" in version:
        tail = version.rsplit("-", 1)[-1]
        if len(tail) == 12 and all(c in "0123456789abcdef" for c in tail):
            return tail
    return version


def modonly(module, repo, version):
    """Write just the go.mod of a version the module graph mentions but the build
    never compiles. Needed when a transitive go.mod names an old golang.org/x
    release: the graph wants its go.mod, not its source."""
    import base64

    out = os.path.join(ROOT, module, "@v")
    os.makedirs(out, exist_ok=True)
    target = os.path.join(out, f"{version}.mod")
    if os.path.exists(target):
        print(f"  = {module} {version} (mod only)")
        return
    ref = _ref_for(version)
    api = f"https://api.github.com/repos/{repo}/contents/go.mod?ref={ref}"
    try:
        with urllib.request.urlopen(api, timeout=120) as resp:
            payload = json.load(resp)
        content = base64.b64decode(payload["content"])
    except urllib.error.HTTPError as exc:
        if exc.code != 404:
            raise
        # Pre-modules releases have no go.mod; the real proxy synthesises one.
        content = f"module {module}\n".encode()
    with open(target, "wb") as fh:
        fh.write(content)
    with open(os.path.join(out, f"{version}.info"), "w") as fh:
        json.dump({"Version": version, "Time": "2020-01-01T00:00:00Z"}, fh)
    print(f"  + {module} {version} (mod only, ref {ref})")


# module path -> GitHub mirror that carries its go.mod (vanity hosts are blocked)
REPOS = {
    "golang.org/x/crypto": "golang/crypto",
    "golang.org/x/mod": "golang/mod",
    "golang.org/x/net": "golang/net",
    "golang.org/x/sync": "golang/sync",
    "golang.org/x/sys": "golang/sys",
    "golang.org/x/term": "golang/term",
    "golang.org/x/text": "golang/text",
    "golang.org/x/tools": "golang/tools",
    "golang.org/x/exp": "golang/exp",
    "gopkg.in/yaml.v2": "go-yaml/yaml",
    "gopkg.in/yaml.v3": "go-yaml/yaml",
    "gopkg.in/check.v1": "go-check/check",
    "sigs.k8s.io/yaml": "kubernetes-sigs/yaml",
}

_MISSING = re.compile(r'(\S+)@([^\s:]+): unrecognized import path "([^"]+)"')


def fix_graph(argv):
    """Runs a go command, adds the go.mod of every version the module graph
    asks for but the proxy does not have, and repeats until the command stops
    complaining or nothing new can be added."""
    if not argv:
        sys.exit("usage: modules.py fix-graph -- <go command...>")
    if argv[0] == "--":
        argv = argv[1:]
    seen = set()
    for _ in range(25):
        proc = subprocess.run(argv, capture_output=True, text=True)
        if proc.returncode == 0:
            print(proc.stdout[-2000:] if proc.stdout else "")
            return 0
        wanted = {(m, v) for m, v, _ in _MISSING.findall(proc.stderr)}
        wanted -= seen
        if not wanted:
            sys.stderr.write(proc.stderr[-4000:])
            return proc.returncode
        for module, version in sorted(wanted):
            seen.add((module, version))
            repo = REPOS.get(module)
            if not repo:
                sys.stderr.write(f"no mirror known for {module}; add it to REPOS\n")
                return proc.returncode
            try:
                modonly(module, repo, version)
            except Exception as exc:  # network or 404: report and keep going
                sys.stderr.write(f"{module} {version}: {exc}\n")
    sys.exit("gave up after 25 rounds")


def main():
    cmd = sys.argv[1] if len(sys.argv) > 1 else "install"
    if cmd == "install":
        for module, repo, version, ref in MODULES:
            build(module, repo, version, ref)
        print(f"proxy ready at file://{ROOT}")
    elif cmd == "add":
        if len(sys.argv) != 6:
            sys.exit(__doc__)
        module, repo, version, ref = sys.argv[2:6]
        build(module, repo, version, ref, force=True)
        print("remember to append this tuple to MODULES so a rebuild keeps it")
    elif cmd == "modonly":
        if len(sys.argv) != 5:
            sys.exit(__doc__)
        module, repo, version = sys.argv[2:5]
        modonly(module, repo, version)
    elif cmd == "fix-graph":
        sys.exit(fix_graph(sys.argv[2:]))
    elif cmd == "list":
        for module, repo, version, _ in MODULES:
            print(f"{module} {version}  <- github.com/{repo}")
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main()
