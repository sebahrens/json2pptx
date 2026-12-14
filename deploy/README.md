# Documentation companion deployment

The Go MCP and llm-wiki MCP are separate processes with distinct responsibilities.
Wiki source is bundled with json2pptx; runtime pages, Git workspace, registry and
index live in writable companion state. No global wiki is registered.

## POSIX native install and stdio MCP

Install an llm-wiki engine (0.5.x or 1.x) from a trusted source checkout with
`cargo install --path . --locked`, then:

```sh
make install-wiki PREFIX="$HOME/.local"
json2pptx-wiki init
json2pptx-wiki search 'column widths' --format json
json2pptx-wiki serve
```

Merge `mcp.wiki.example.json` into your client's MCP configuration beside the
json2pptx entry. The launcher requires a POSIX shell and Git. On Windows
`install.ps1` installs the PowerShell launcher `json2pptx-wiki.ps1`
(`scripts/wiki.ps1`, PowerShell 5.1 or later and Git) with the same commands and
environment variables; use `powershell -File json2pptx-wiki.ps1 serve` as the MCP
command, or use the container companion. From a repository checkout use
`scripts/wiki.sh` or `scripts\wiki.ps1` directly. State lives in the per-OS state
directory (`json2pptx paths --kind state`, `wiki` folder) unless
`JSON2PPTX_WIKI_STATE_DIR` says otherwise.
Set `JSON2PPTX_WIKI_ENGINE` for an engine binary outside PATH or not named `llm-wiki` and `JSON2PPTX_WIKI_STATE_DIR`
for a dedicated writable state directory. No embedding service is needed.

To search deployment pages beside the bundled ones, set `JSON2PPTX_WIKI_EXTRA_DIR`
to a directory of Markdown pages with llm-wiki frontmatter (default: `wiki-extra` in
the per-OS data directory), or package it with
`make install-wiki PREFIX=... WIKI_EXTRA=<dir>`. The launcher copies the pages into
its runtime workspace after the bundled pages and fails on a path that collides.
In the container companion, mount the directory and set `JSON2PPTX_WIKI_EXTRA_DIR`.

## Container companion

The companion Dockerfile builds the engine with its Cargo.lock, installs the one
binary it produces as `llm-wiki` and applies the wrapper's version rule (0.5.x or
1.x). The engine source is not bundled or defaulted: supply it as the `llm_wiki`
build context, either through `LLM_WIKI_SOURCE` for Compose (a git URL with a pinned
ref, or a local path) or `--build-context` for `docker buildx build`. Example:
`LLM_WIKI_SOURCE=https://github.com/geronimo-iia/llm-wiki.git#v1.2.0`. Pin a commit or
tag you have inspected rather than a floating branch; this integration does not
invent a binary download URL.

HTTP serving needs an engine that enforces a bearer token (`[serve] http_token`).
`json2pptx-wiki serve --http` probes for that and refuses to start otherwise; the
public llm-wiki 1.x has no token check and binds every interface, so use stdio with
it, or put an authenticating proxy in front and do not publish its port.

Use a trusted local checkout when the source repository requires credentials:

```sh
docker buildx build --load -t json2pptx-wiki:local \
  --build-context llm_wiki=/path/to/trusted/llm-wiki \
  -f Dockerfile.wiki .
```

In a release archive, run the container build from its `wiki-source/` directory.
For a stdio container companion after building, use
`docker run --rm -i -v json2pptx-wiki-state:/data json2pptx-wiki:local`.
The HTTP Compose add-on is designed to be merged with an existing Go deployment.

The builder uses `--locked` and checks the built executable's version against the
same rule. Container builds require access to the pinned base image and Cargo.lock
dependencies.

To add an HTTP companion to the existing deployment:

```sh
# Generate a dedicated bearer token and set it in your deployment environment.
# It must contain at least 32 letters/digits or ._~- characters.
export JSON2PPTX_WIKI_HTTP_TOKEN='replace-with-a-dedicated-token-of-at-least-32-characters'
LLM_WIKI_SOURCE=https://github.com/geronimo-iia/llm-wiki.git#v1.2.0 docker compose -f docker-compose.yml -f deploy/docker-compose.wiki.yml up --build
```

If the upstream Git context requires credentials, use the trusted local build
above instead. With the existing Go deployment already running, start only the
companion from that local image, without rebuilding or pulling:

```sh
LLM_WIKI_SOURCE=https://github.com/geronimo-iia/llm-wiki.git#v1.2.0 docker compose -f docker-compose.yml -f deploy/docker-compose.wiki.yml \
  up -d --no-build --pull never wiki
```

The Compose service uses the explicit `json2pptx-wiki:local` tag produced by the
local build. `up --build` builds from the `LLM_WIKI_SOURCE` context, which Compose
requires you to set (also for `config --quiet`).

The wiki endpoint is `http://localhost:8081/mcp`; supply
`Authorization: Bearer <your token>`. The host port binds only to loopback.
The engine requires authentication for the container's non-loopback listener;
the wrapper writes that runtime token into a private config file and never
prints it. The companion source lives at `/opt/json2pptx`; its named volume
`wiki-state` holds the independent runtime workspace and index at `/data`.
The Go service remains on its existing port and transport.

The source-build runtime intentionally reuses the pinned Rust image for Git and
runtime libraries; it favors a verifiable working build over a smaller unverified
release image. The built image passed stdio MCP discovery/search and authenticated
HTTP initialization/search; unauthenticated HTTP requests returned 401.

## Canonical source and local edits

`docs/wiki` is the versioned source. The wrapper seeds runtime content once into
`STATE/repository/wiki`, avoiding the installed engine's nested-root ingest bug.
First launch and runtime content changes validate, ingest and lint all pages with
`auto_commit=false`. Unchanged launches reuse registration and the index. Content
fingerprints detect edits even with preserved timestamps; missing indexes are
rebuilt, and failed validation or lint prevents startup.
MCP content writes stay in this runtime workspace. They never silently modify
packaged files or the checkout; copy reviewed changes back into source explicitly.
The wrapper warns when the bundled source fingerprint changes, preserving runtime
files. For a new documentation release, choose a new state directory/volume and retain
or export local changes from the old one before switching. Do not expect a restart
to overwrite maintained runtime pages.

See `docs/wiki/wiki-engine-and-deployment.md` for exploration tools and limitations.

## Focused verification

```sh
JSON2PPTX_WIKI_ENGINE=/path/to/llm-wiki python3 scripts/test-wiki-companion.py --http
shellcheck scripts/wiki.sh
LLM_WIKI_SOURCE=https://github.com/geronimo-iia/llm-wiki.git#v1.2.0 docker compose -f docker-compose.yml -f deploy/docker-compose.wiki.yml config --quiet
```

The smoke test runs the installed engine, initializes stdio MCP, lists real tools,
and calls stats, search, sections, content read, config, schema, ingest and lint.
Lint errors fail the smoke test. Repository links are checked for portable targets,
and repeat-launch checks verify cache reuse and refresh after runtime edits. It also
checks restart persistence, interrupted seeds, changed-bundle warnings, double-install
removal of obsolete packaged files, and absence of commits/writeback. With `--http`
it also checks unauthorized rejection, initialization and authenticated search
through `/mcp`, including a `localhost:port` Host header. Run one companion
process per state directory; use separate directories for independent deployments.
An interrupted seed remains in a private sibling temporary directory until cleanup;
only a complete seed is renamed into the runtime repository. Concurrent bootstrap
attempts fail clearly without overwriting data. After a forcibly killed initializer,
choose a fresh state directory or inspect/remove its stale `.seed-lock` only when
no initializer is running. Existing runtime pages are never removed automatically.

Linux and Windows release archives both contain `wiki-source/` with pages, schemas,
configuration, deployment guidance and companion build/launcher files. The POSIX
archive installer installs the launcher and replaces the owned packaged source
bundle, removing obsolete files. The Windows installer copies documentation source
only; it does not claim that a shell script is a native Windows executable.
Packaged source replacement never touches the independent runtime state directory.
