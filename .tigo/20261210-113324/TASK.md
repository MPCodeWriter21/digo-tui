# Recognize special directories in listings

- STATUS: CLOSED
- PRIORITY: 65
- TAGS: explorer, analysis, ui

Detect well-known directory roles so Digo can label them instead of treating every folder the same.

Kinds to cover: git repositories and .git directories, Python virtual environments (pyvenv.cfg), Node projects (package.json) and node_modules, VS Code config directories, Chrome and Firefox profiles, IPython profiles, Cargo target directories, and generic cache directories marked with CACHEDIR.TAG.

Detection uses directory names plus one-level marker files with bounded reads; no deep recursive parsing. Explorer entries and Temp finder results carry the detected kind and show a short label. Unit tests cover each kind and the negative cases.
