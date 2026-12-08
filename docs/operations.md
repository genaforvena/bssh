# How this repository is built

Three [Mishe](https://github.com/genaforvena) minds work here: `builder` writes code, `breaker`
tests and reviews it, `docs` keeps the documentation true. The rules they follow are in
[AGENTS.md](../AGENTS.md).

- `tools/gate.sh` is the quality gate (format, vet, tests). It runs before every commit that touches
  Go files, and CI runs the same.
- Every commit on `main` is pushed automatically (`tools/post-commit-push.sh`).
- `duties.json` and `checks/` are the detectors: acceptance rows still open, the gate, unpushed
  commits, CI, documentation lagging behind code, leftover test containers and disk use.
