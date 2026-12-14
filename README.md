# ModelDock

[![Release](https://img.shields.io/github/v/release/AmaneSwiss/modeldock?logo=github&style=for-the-badge)](https://github.com/AmaneSwiss/modeldock/releases/latest)
[![Docker Size](https://img.shields.io/docker/image-size/amaneswiss/modeldock/latest?logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock/tags)
[![Docker Pulls](https://img.shields.io/docker/pulls/amaneswiss/modeldock?label=Pulls&logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock)
[![Docker Stars](https://img.shields.io/docker/stars/amaneswiss/modeldock?label=Stars&logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock)
[![Build Status](https://img.shields.io/github/actions/workflow/status/AmaneSwiss/modeldock/build-and-release.yml?logo=github&branch=main&style=for-the-badge)](https://github.com/AmaneSwiss/modeldock/actions/workflows/build-and-release.yml)
[![License](https://img.shields.io/github/license/AmaneSwiss/modeldock?logo=apache&style=for-the-badge)](LICENSE)

---

ModelDock downloads selected files from Hugging Face, serves them on your network, and routes inference requests to Ollama and Strata. The Go binary includes a multilingual web interface and needs no Node.js, Python, CDN, or external database. You can serve files with ModelDock alone. Text generation requires a compatible inference server.

## Quick start

Open **Releases** on the GitHub repository and select the latest release. Under **Assets**, download the file for your system and save it in a folder named `dist`. The binary includes the web interface. You can also [build from source](#storage-and-builds) or [use Docker Compose](#docker-compose).

| System | Intel / AMD x64 | ARM64 |
| --- | --- | --- |
| Linux | `modeldock-linux-amd64` | `modeldock-linux-arm64` |
| macOS | `modeldock-darwin-amd64` | `modeldock-darwin-arm64` (Apple silicon) |
| Windows | `modeldock-windows-amd64.exe` | `modeldock-windows-arm64.exe` |

Compare the file's SHA-256 hash with its entry in `SHA256SUMS` from the same release. Run the commands below from the folder containing `dist`, adjusting the filename for your processor.

### Linux x86-64

```sh
chmod +x ./dist/modeldock-linux-amd64
./dist/modeldock-linux-amd64
```

### macOS on Apple silicon

```sh
chmod +x ./dist/modeldock-darwin-arm64
./dist/modeldock-darwin-arm64
```

### Windows x64 in PowerShell

```powershell
.\dist\modeldock-windows-amd64.exe
```

Open [ModelDock](http://127.0.0.1:8787) and sign in with the [admin key](#access-keys). By default, the standalone binary connects to Ollama at `http://127.0.0.1:11434`. Set `OLLAMA_URL` to an empty string to disable it. To connect a running Strata server, set `STRATA_API_KEY` and `STRATA_URL=http://127.0.0.1:8080`. Enter backend URLs **without** the `/v1` suffix.

## Access keys

At startup, ModelDock generates a separate key from 32 cryptographically random bytes for each missing or empty value. **Only generated keys appear in the startup log.** This also applies to local runs. Configured keys remain unchanged. The admin and API keys must be different.

| Variable | Purpose |
| --- | --- |
| `MODELDOCK_ADMIN_KEY` | Sign in to the web interface and use the management API |
| `MODELDOCK_API_KEY` | Authenticate clients for inference and file access with a bearer token |

When running the binary, look in the terminal for the generated keys. With Docker Compose, run the following command from the project directory.

```sh
docker compose logs --tail=30 modeldock
```

To sign in, copy just the value after `MODELDOCK_ADMIN_KEY=`. The browser stores the key for the current tab until you sign out or close the tab.

Generated keys last until the process restarts. ModelDock keeps them out of the model catalog and does not write them to `.env`. After a restart, sign in again or update any clients that used a generated key.

**Startup logs contain generated keys in plain text.** Anyone who can read those logs can use the keys. Remove keys before sharing logs. For persistent access, set the variables before startup or use a local `.env` with Docker Compose. After editing `.env`, run `docker compose up -d` to apply changes.

## Docker Compose

Download [docker-compose.yml](docker-compose.yml) into an empty directory. This file is all you need to run the [Docker Hub image](https://hub.docker.com/r/amaneswiss/modeldock) on Linux AMD64 or ARM64. From that directory, create the storage folder and start ModelDock.

```sh
mkdir -p models
export MODELDOCK_UID="$(id -u)"
export MODELDOCK_GID="$(id -g)"
docker compose up -d
```

Open [ModelDock](http://127.0.0.1:8787) and sign in with the [admin key](#access-keys). Run `docker compose up -d --pull always` to update. To stay on one application build, replace `latest` in `docker-compose.yml` with its tag, such as `build-42`.

To build from source instead, run `docker compose -f docker-compose.build.yml up -d --build` from the repository root. This uses the same settings and tags the local image as `modeldock:local`.

Compose can start without a `.env` file. It reads `.env` next to `docker-compose.yml`, including when you launch it from the VS Code task. To customize startup, copy [`.env-example`](.env-example) to `.env` and edit the [environment variables](#environment-variables) you need. Alternatively, this command generates two keys for a new installation and leaves any existing `.env` intact.

```sh
if [ ! -e .env ]; then
  (umask 077
   set -eC
   admin=$(openssl rand -hex 32)
   client=$(openssl rand -hex 32)
   printf 'MODELDOCK_ADMIN_KEY=%s\nMODELDOCK_API_KEY=%s\n' "$admin" "$client" > .env)
fi
```

## Environment variables

ModelDock starts without command-line arguments. Docker Compose reads optional overrides from `.env`. For a standalone binary, export the variables in your shell. The binary reads the process environment directly. Explicit CLI flags override environment values.

| Environment variable | Standalone default | Docker default | Optional CLI flag |
| --- | --- | --- | --- |
| `MODELDOCK_LISTEN` | `127.0.0.1` | `0.0.0.0` | `-listen` |
| `MODELDOCK_PORT` | `8787` | `8787` | `-port` |
| `MODELDOCK_DATA` | `models` | `/models` inside the container | `-data` |
| `MODELDOCK_CHECK_INTERVAL` | `24h` | `24h` | `-check-interval` |
| `MODELDOCK_PUBLIC_API` | `false` | `false` | `-public-api` |
| `OLLAMA_URL` | `http://127.0.0.1:11434` | Empty (disabled) | `-ollama` |
| `STRATA_URL` | Empty (disabled) | Empty (disabled) | `-strata` |

Leave `MODELDOCK_ADMIN_KEY` and `MODELDOCK_API_KEY` empty to generate [session keys](#access-keys). The optional `HF_ACCESS_TOKEN` and `STRATA_API_KEY` default to empty. Inside Docker, use backend URLs reachable from the container, such as `http://host.docker.internal:11434` for an Ollama server listening on the host network.

### Docker Compose settings

| Variable in `.env` | Default | Purpose |
| --- | --- | --- |
| `MODELDOCK_DATA` | `./models` | Writable storage directory on the host |
| `MODELDOCK_CONTAINER_DATA` | `/models` | Mount destination and value of `MODELDOCK_DATA` inside the container |
| `MODELDOCK_UID` / `MODELDOCK_GID` | `1000` / `1000` | User and group that own the storage directory |
| `MODELDOCK_PORTS` | Same port on host and container | Optional override for Docker's port mapping |

Set `MODELDOCK_PORT=9000` to listen on port 9000 and publish it on the host. Keep `MODELDOCK_LISTEN=0.0.0.0` inside Docker so forwarded traffic reaches the container. To limit access to the host, set `MODELDOCK_PORTS=127.0.0.1:9000:9000`.

Older combined addresses such as `MODELDOCK_LISTEN=0.0.0.0:8787` still work. The embedded port takes precedence over `MODELDOCK_PORT`. When migrating, remove the port from `MODELDOCK_LISTEN` and remove any fixed `MODELDOCK_PORTS` mapping to let Compose follow `MODELDOCK_PORT`.

## Using the web interface

1. Search the **Catalog** and select a repository. Results include up to 30 repositories ordered by download count. **GGUF only** filters repositories. Their file lists can still contain configuration files and other formats.
2. Select the files you need. Filtering files within the same repository preserves your selection. Check disk space and license terms before downloading. For gated models, request access on Hugging Face and start ModelDock with an authorized `HF_ACCESS_TOKEN`.
3. Choose a relative destination folder and click **Download**. Files are stored under `<data>/<folder>/<owner>/<repo>/<commit>/<file>`. Each repository, revision, and filename combination is queued once. The destination folder applies to new downloads. To move the library, stop ModelDock, move the entire data directory, and update `MODELDOCK_DATA`.
4. In **Library**, pause or resume downloads, copy URLs, and use **Import into Ollama** to register a compatible single-file GGUF model under an unused name. ModelDock transfers the file over HTTP. Allow room for a second copy in Ollama. Split GGUF models, mmproj files, and Safetensors files can be served as downloads. The import wizard supports complete single-file GGUF models only. Architecture, chat templates, and tool support depend on the model and runtime.
5. Under **API & models**, copy the model ID reported by the backend. ModelDock reserves the `strata/` prefix for Strata and removes it before forwarding requests. It streams backend responses unchanged.

### Language

Use the globe on the sign-in screen or in the header to switch languages. **Automatic** follows the browser’s ordered language preferences. It also checks the language exposed by the browser’s internationalization settings, which may reflect the operating system. A website cannot read an OS language the browser does not expose. If none of the available preferences match, ModelDock uses English.

Regional variants use a matching translation while retaining the regional format for numbers and dates in automatic mode. For example, `de-CH` uses German text and Swiss formatting. Chinese uses the requested writing system or the regional default. Arabic, Hebrew, and Persian use a right-to-left layout. Model IDs, URLs, and paths keep their original text direction.

Choose a language explicitly to override detection. ModelDock remembers the choice in this browser for the current address and synchronizes open tabs. Select **Automatic** to resume following the browser. Switching languages preserves the current search, file selection, and appearance.

The 30 interface options cover Arabic, Bengali, Chinese (Simplified and Traditional), Czech, Danish, Dutch, English, Finnish, French, German, Greek, Hebrew, Hindi, Indonesian, Italian, Japanese, Korean, Norwegian Bokmål, Persian, Polish, Portuguese, Romanian, Russian, Spanish, Swedish, Thai, Turkish, Ukrainian, and Vietnamese. All translations are embedded in the application. The CLI, server logs, API messages, and technical diagnostics remain in English. Model names and third-party messages are displayed as supplied.

### Appearance

Choose **Appearance** in the header or use the half-filled circle on the sign-in screen. **System** follows your browser’s color scheme and responds to changes while the page is open. Select **Light** or **Dark** to override it. Available accent colors are Green, Blue, Purple, Teal, Orange, and Pink.

The browser remembers your settings for this server address and syncs them across open tabs. **Reset** restores System mode and the green accent.

## Updates

ModelDock checks available files against each Hugging Face repository’s default branch at startup and every 24 hours. The schedule runs with the web interface closed. Set `MODELDOCK_CHECK_INTERVAL=6h` to check every six hours or `MODELDOCK_CHECK_INTERVAL=0` to disable scheduled online checks. Local GGUF validation stays active.

- **Library → Check now** checks all available files and shows the time, new revision, and any errors for each file.
- **Update now** replaces the selected file once.
- **Install updates automatically** is off by default. Enable it per file or for a new download selection. ModelDock saves the choice across restarts. Enabling it when an update is available immediately queues that revision.
- **Latest URL** uses `/resolve/main/` and follows replacements. **Revision URL** contains the commit ID and expires when ModelDock replaces that revision.

ModelDock tracks each file by its repository path and compares the LFS SHA-256 or Git blob ID. Changing a README alone does not trigger a download of unchanged weights. ModelDock reports removed or renamed files and never selects another quantization or model family on its own.

Allow enough disk space for both versions. ModelDock downloads the selected revision to a separate file, validates it, and saves the new catalog entry before removing the previous file. If the download or validation fails, the previous version stays available. A commit-specific URL always refers to its original revision.

**Updates apply to individual files.** Shards and model packs may temporarily contain mixed revisions. Check all parts before using them. Copies already imported into Ollama and models running in Strata remain unchanged. To use the new version, import it under an unused name or activate the matching Strata pack.

## GGUF validation

ModelDock validates `.gguf` files locally in Go without running model code or loading weights for inference. The checks follow the byte-range approach in [gguf-check](https://github.com/nicremo/gguf-check), the [GGUF specification](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md), and the [GGML block sizes](https://github.com/ggml-org/llama.cpp/blob/master/gguf-py/gguf/constants.py).

- ModelDock checks the signature, version (v2 or v3), metadata lengths, dimensions, block sizes, tensor positions, and expected end of file. It rejects unsupported types and files it cannot validate.
- Only the required zero padding is allowed between the header and data or between tensors. A file may end immediately after the last tensor or after complete zero padding to the next alignment boundary. Truncated data, extra gaps, and appended bytes fail validation.
- ModelDock checks each download before publication, existing catalog entries at startup, files during update checks, and files before serving them or importing them into Ollama. It blocks access to invalid local files and leaves them on disk. After fixing a file, select **Check now**.

These checks detect unexpected bytes outside declared data regions. They do not analyze the meaning of model weights, inspect chat templates, or scan the host for malware. ModelDock calculates the content hash during download. Later structural checks skip rereading the complete weights. A valid structure alone does not guarantee that a file is trustworthy.

## LAN access

The standalone binary binds to loopback by default. For persistent LAN access, configure both keys in advance. Reserve the admin key for the web interface and management API. The client key grants inference and access to **all published files**, including private files you downloaded with permission.

```sh
# Use distinct values from your secret manager.
export MODELDOCK_ADMIN_KEY='<admin-key>'
export MODELDOCK_API_KEY='<client-key>'
export STRATA_API_KEY='<strata-key>'
export MODELDOCK_LISTEN=0.0.0.0
export MODELDOCK_PORT=8787
export MODELDOCK_DATA=/srv/modeldock
export OLLAMA_URL=http://127.0.0.1:11434
export STRATA_URL=http://127.0.0.1:8080
./dist/modeldock-linux-amd64
```

Replace the placeholders and disable unused backends. For file serving alone, set `OLLAMA_URL` and `STRATA_URL` to empty strings. ModelDock serves HTTP. For network access, use HTTPS on a reverse proxy, forward the `Authorization` header, disable response buffering for streams, and allow long-running requests. Configure both keys behind a proxy even when the service binds to loopback.

Setting `MODELDOCK_PUBLIC_API=true` allows anyone who can reach the server to access files and inference without a token. Management always requires the admin key. For clients that cannot set authorization headers, consider a local reverse proxy with restricted access.

## Clients

Replace `https://modeldock.example` with your server address. For a direct local connection, use `http://127.0.0.1:8787`. Supply your configured or generated API key to the client.

| Client | Configuration |
| --- | --- |
| OpenAI-compatible SDK | Set the base URL to `https://modeldock.example/v1`, supply `MODELDOCK_API_KEY`, and select an ID from `GET /v1/models`. |
| VS Code | In the Language Models editor, select **Add Models → Custom Endpoint → Chat Completions**. Enter `https://modeldock.example/v1/chat/completions`, the API key, and the model ID. Choose a model with tool support for agents. |
| Ollama client | For a local instance explicitly started with `MODELDOCK_PUBLIC_API=true`, set `OLLAMA_HOST=http://127.0.0.1:8787` and run `ollama list` or `ollama run <imported-name>`. Protected endpoints require a bearer header. The proxy excludes pull, delete, push, and other management operations. |
| Strata 0.2.29 | Strata runs as a separate backend with one active model. Connect it using `STRATA_URL`. Switch packs in Strata. |

### OpenCode

This example uses the [OpenCode V2 provider format](https://opencode.ai/docs/providers/) in `opencode.jsonc`. The local alias is `coder`. Copy the exact `modelID` from the web interface and set `MODELDOCK_API_KEY` on the client.

```json
{
  "$schema": "https://opencode.ai/config.json",
  "model": "modeldock/coder",
  "providers": {
    "modeldock": {
      "env": ["MODELDOCK_API_KEY"],
      "package": "@opencode/ai/providers/openai-compatible",
      "settings": { "baseURL": "https://modeldock.example/v1" },
      "models": { "coder": { "modelID": "coder:latest" } }
    }
  }
}
```

### Serving files to Strata

For the Qwen4 family, Strata 0.2.29 supports the additional source `STRATA_QWEN4_SOURCE` in `terminal/strata_control/qwen4_family.py`. If filenames and checksums match the pack exactly, set the base URL to `https://modeldock.example/<owner>/<repo>/resolve/<commit>` and append a subdirectory if needed. Strata adds the filenames.

Make sure the downloader can access those files. If necessary, restrict reverse proxy access to that path and the Strata host. Never send ModelDock keys to external servers as Hugging Face tokens. Other sources can remain active in Strata. Strata requires files that match its pack format.

## HTTP API

```sh
BASE=http://127.0.0.1:8787
curl -H "Authorization: Bearer $MODELDOCK_API_KEY" "$BASE/v1/models"
curl -N -H "Authorization: Bearer $MODELDOCK_API_KEY" -H 'Content-Type: application/json' \
  "$BASE/v1/chat/completions" \
  -d '{"model":"coder:latest","messages":[{"role":"user","content":"Hello"}],"stream":true}'
```

| Route | Behavior |
| --- | --- |
| `GET /api/models?search=qwen` | Lists local repositories. For mixed revisions, `sha` is `main` and each file includes its own `revision`. |
| `GET /api/models/{owner}/{repo}[/revision/{sha}]` | Lists local files and sizes for the selected revision. |
| `GET` or `HEAD /{owner}/{repo}/resolve/{revision}/{path}` | Serves a local file with ETag, X-Repo-Commit, and HTTP Range support. Use `main` for the last available entry queued for that path or the full commit SHA to pin a revision. |
| `GET /v1/models` | Combines model lists. Available backends continue to supply results if another backend fails. |
| `POST /v1/chat/completions`, `/v1/completions`, `/v1/embeddings`, `/v1/responses` | Routes by `model`. Support depends on the backend. The request limit is 32 MiB. |
| `GET /api/tags`, `/api/version`, `/api/ps` | Returns Ollama information. |
| `POST /api/chat`, `/api/show`, `/api/generate`, `/api/embed`, `/api/embeddings` | Forwards native Ollama requests. |

The local Hub API supports a subset of Hugging Face operations. Only selected files are downloaded. Missing files return HTTP 404. Clients that require additional Hub operations may need to connect to Hugging Face directly.

### Management API

Send the admin key as a bearer token. Use JSON for POST requests.

| Request | Input or response |
| --- | --- |
| `GET /manage/search?q=qwen&gguf=1` | Searches Hugging Face with an optional GGUF filter. |
| `GET /manage/files?repo=org/name` | Returns `sha` and `siblings` for selection. |
| `POST /manage/downloads` | `{"repo":"org/name","revision":"<sha>","folder":"llm","files":["model.gguf"],"autoUpdate":false}` |
| `GET /manage/state` | Returns the storage root, configured backends, and jobs. |
| `POST /manage/check` | Send `{}` to start a background check. The state endpoint reports `checking` and each file’s `checkedAt` and `verifiedAt` in Unix seconds, plus `next`, `blocked`, and `checkError`. |
| `POST /manage/jobs/{id}/auto` | `{"enabled":true}` or `{"enabled":false}` |
| `POST /manage/jobs/{id}/update` | Send `{}` to install the last detected revision. |
| `POST /manage/jobs/{id}/pause` or `/retry` | Send `{}` to pause or resume a download. |
| `POST /manage/jobs/{id}/import` | `{"model":"coder"}` |

## Storage and builds

One worker processes downloads and imports in sequence. Each instance needs a separate data directory. ModelDock stores the catalog in `.modeldock.json` and partial downloads under `.partial/`. Downloads are pinned to a commit ID. ModelDock checks the size and compares SHA-256 when an LFS checksum is available. Only complete files are published. Paths support simple ASCII filenames without a leading dot. Each selection can contain up to 500 files.

Build with Go 1.25 or later. The project has no external Go modules. Race tests require a supported platform and a C compiler.

```sh
go test -buildvcs=false -race ./...
go vet -buildvcs=false ./...
go build -buildvcs=false -o modeldock .
sh build.sh
```

On a Linux build host, the script produces six unsigned binaries for Linux, macOS, and Windows on amd64 and arm64, plus `dist/SHA256SUMS`.

See the [Hub API](https://huggingface.co/docs/hub/api), [Ollama model creation](https://docs.ollama.com/api/create), [Ollama OpenAI compatibility](https://docs.ollama.com/api/openai-compatibility), and [VS Code custom endpoints](https://code.visualstudio.com/docs/agent-customization/model-providers) for integration details.

### Automatic GitHub releases

The [Build and Release workflow](.github/workflows/build-and-release.yml) runs Go vet, race tests, and translation checks, then builds all six binaries with `build.sh`. After verifying the checksums, it publishes the binaries and `SHA256SUMS` and calls the [Docker workflow](.github/workflows/docker.yml).

Automatic releases use the same name for the workflow run, artifact, Git tag, release title, and Docker tag. For example, run 42 produces `build-42` and `amaneswiss/modeldock:build-42`. The Git tag points to the triggering commit. A force push to `main` leaves existing release tags in place. A rerun keeps its original build number.

| Changes pushed to `main` | GitHub release | Docker image | Docker Hub overview |
| --- | --- | --- | --- |
| Application files, including mixed pushes | New release | Release tag | After updating `latest` |
| Only `Dockerfile`, `.dockerignore`, or `.github/workflows/docker.yml` | None | Rebuild current tag | After updating `latest` |
| Only `README-DH.md`, optionally with `README.md` | None | None | Updated directly |
| Only `README.md`, `docker-compose.yml`, or `docker-compose.build.yml` | None | None | No change |

Docker and documentation changes do not increment the application build number. When a push changes both the application and Docker files, the release workflow starts a single image build.

Enable GitHub Actions and allow the publish job to use `contents: write` with the built-in `GITHUB_TOKEN`. No personal token or manual tag is needed. If an upload fails, rerun the workflow from **Actions** to resume the draft. Reruns leave published releases unchanged.

### Docker Hub publishing

In the ModelDock GitHub repository, open **Settings → Environments** and create the `DOCKER` environment. Set the environment variable `DOCKERHUB_ACCOUNT` to the Docker Hub username and the environment secret `DOCKERHUB_TOKEN` to a Docker Hub personal access token. The [description action](https://github.com/peter-evans/dockerhub-description#action-inputs) requires **Read, Write, Delete** permissions to update the repository overview.

The Docker workflow verifies the Linux binaries against `SHA256SUMS`, starts the AMD64 image, and tests the web interface. It then pushes a multi-platform image for AMD64 and ARM64. Only images built from the current latest GitHub release can update `amaneswiss/modeldock:latest`.

Docker-only rebuilds download `modeldock-linux-amd64`, `modeldock-linux-arm64`, and `SHA256SUMS` from the latest GitHub release. All three assets must be available. A rebuild updates the same `build-<number>` image tag and `latest` while leaving the GitHub release unchanged. Pin the image by digest if you need identical image contents across deployments.

Publishing a release manually also runs the tests and builds the image from the tagged source. Use a Docker-compatible release tag other than `latest`. If the Docker push fails, rerun the failed job in **Actions** to retry the same release.

The Docker workflow publishes [README-DH.md](README-DH.md) from `main` as the Docker Hub overview and preserves the short description.

## Interface tests

Run these optional development checks from the project root with Node.js 22 or newer. The layout check also requires Chromium on the path or a `CHROMIUM` environment variable pointing to its executable.

```sh
node tests/locales.mjs
node tests/layout.mjs
```

The first test checks translation keys, placeholders, regional language matching, and fallback behavior. The second uses local fixtures for the catalog, library, API page, and dialogs. It exercises all locales in both color schemes at widths from 320 to 1440 CSS pixels, checks for overflow and missing glyphs, and verifies that language selection survives a reload. Font coverage depends on the browser and fonts installed on the client.
