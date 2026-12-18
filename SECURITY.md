# Security policy

## Supported versions

Only the latest release receives security fixes.

| Version        | Supported |
| -------------- | --------- |
| Latest release | Yes       |
| Older releases | No        |

## Reporting a vulnerability

Do not open a public GitHub issue for a security vulnerability.

Report it privately through [GitHub Security Advisories](https://github.com/y3owk1n/yomi/security/advisories/new) or contact [@y3owk1n](https://github.com/y3owk1n).

## Security model

### What yomi reads

yomi reads the frames and models its caller gives it. A frame is screen
content, so it can hold passwords, messages and anything else on the screen.
yomi keeps a frame and the text read from it only for the call. It writes no
logs and no files.

### No network access

yomi makes no network connections and sends no telemetry. The models are
compiled into the packages under `models/`, so nothing downloads at run time.

### Pure Go

yomi uses no cgo and no `unsafe`, and it runs no other program.

### Models from elsewhere

`LoadModel` loads a model from any `fs.FS`, and `yomi read -model-dir` from
any directory. Report a malformed `model.json` or `weights.bin` that crashes
yomi or takes unbounded memory. A model decides the text yomi returns, so load
only models you trust.
