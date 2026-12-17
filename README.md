# ModelDock

[![Release](https://img.shields.io/github/v/release/AmaneSwiss/modeldock?logo=github&style=for-the-badge)](https://github.com/AmaneSwiss/modeldock/releases/latest)
[![Docker Size](https://img.shields.io/docker/image-size/amaneswiss/modeldock/latest?logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock/tags)
[![Docker Pulls](https://img.shields.io/docker/pulls/amaneswiss/modeldock?label=Pulls&logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock)
[![Docker Stars](https://img.shields.io/docker/stars/amaneswiss/modeldock?label=Stars&logo=docker&style=for-the-badge)](https://hub.docker.com/r/amaneswiss/modeldock)
[![Build Status](https://img.shields.io/github/actions/workflow/status/AmaneSwiss/modeldock/build-and-release.yml?logo=github&branch=main&style=for-the-badge)](https://github.com/AmaneSwiss/modeldock/actions/workflows/build-and-release.yml)
[![License](https://img.shields.io/github/license/AmaneSwiss/modeldock?logo=apache&style=for-the-badge)](LICENSE)

Download models from Hugging Face once and share them across your network. ModelDock checks for updates and validates GGUF files. To chat or generate code, connect Ollama or Strata.

- **Start here** · [Standalone app](#quick-start) · [Docker Compose](#docker-compose) · [Sign in](#access-keys)
- **Manage models** · [Downloads and sharing](#using-the-web-interface) · [Storage](#storage-and-backups) · [Updates](#updates) · [GGUF validation](#gguf-validation)
- **Use models** · [Ollama and Strata](#connect-ollama-or-strata) · [Clients](#clients) · [HTTP API](#http-api) · [Management API](#management-api)
- **Configure ModelDock** · [Language](#language) · [Appearance](#appearance) · [Environment variables](#environment-variables) · [LAN access](#lan-access) · [Troubleshooting](#troubleshooting)

![ModelDock catalog in dark mode showing Hugging Face search results and GGUF files available for download](modeldock.png)

## Quick start

To download and share files, you only need ModelDock. The multilingual web interface is included. You can connect [Ollama or Strata](#connect-ollama-or-strata) later for text generation.

Choose the standalone app below or [start with Docker Compose](#docker-compose).

### Standalone app

Open the [latest release](https://github.com/AmaneSwiss/modeldock/releases/latest) and download the file for your system under **Assets**. Compare its SHA-256 hash with the matching entry in `SHA256SUMS` from the same release.

| System | Intel / AMD x64 | ARM64 |
| --- | --- | --- |
| Linux | `modeldock-linux-amd64` | `modeldock-linux-arm64` |
| macOS | `modeldock-darwin-amd64` | `modeldock-darwin-arm64` (Apple silicon) |
| Windows | `modeldock-windows-amd64.exe` | `modeldock-windows-arm64.exe` |

Open a terminal in the folder where you saved the file. Run the matching command below, adjusting the filename for your processor. Keep the terminal open while you use ModelDock.

#### Linux x86-64

```sh
chmod +x ./modeldock-linux-amd64
./modeldock-linux-amd64
```

#### macOS on Apple silicon

```sh
chmod +x ./modeldock-darwin-arm64
./modeldock-darwin-arm64
```

#### Windows x64 in PowerShell

```powershell
.\modeldock-windows-amd64.exe
```

Open [ModelDock](http://127.0.0.1:8787) and [sign in](#access-keys). The standalone app listens on this computer only by default. See [LAN access](#lan-access) to connect from another device.

## Docker Compose

Save [docker-compose.yml](docker-compose.yml) in an empty folder. It uses the [ModelDock image](https://hub.docker.com/r/amaneswiss/modeldock) for Linux AMD64 and ARM64. No other files are required.

**Network access** — Compose publishes port `8787` on all host interfaces by default. For local access only, create a `.env` file next to `docker-compose.yml` with `MODELDOCK_PORTS=127.0.0.1:8787:8787` before starting.

Run these commands in the same folder on Linux or macOS. They create the storage folder and run ModelDock with your user and group IDs.

```sh
mkdir -p models
export MODELDOCK_UID="$(id -u)"
export MODELDOCK_GID="$(id -g)"
docker compose up -d
docker compose logs --tail=30 modeldock
```

Open [ModelDock](http://127.0.0.1:8787) on the host and [sign in](#access-keys). From another device, replace `127.0.0.1` with the server address.

- **Customize settings** — Copy [`.env-example`](.env-example) to `.env` for a new installation or edit your existing `.env`. See [environment variables](#environment-variables) for storage, ports and server URLs. Run `docker compose up -d` to apply changes.
- **Update ModelDock** — Run `docker compose up -d --pull always`. To keep a particular version, replace `latest` in the Compose file with its release tag, such as `build-42`.

## Access keys

ModelDock generates a random key for each missing or empty value at startup. **Only generated keys appear in the startup log.** If you set your own keys, use those values instead.

| Variable | Purpose |
| --- | --- |
| `MODELDOCK_ADMIN_KEY` | Sign in to the web interface and use the management API |
| `MODELDOCK_API_KEY` | Authenticate clients for inference and file access with a bearer token |

1. For a generated key, find the latest `MODELDOCK_ADMIN_KEY=` line in the terminal or run `docker compose logs --tail=30 modeldock`.
2. Copy just the value after `=` into **Admin key** and select **Sign in**. The browser remembers it in this tab until you close the tab or choose **Access → Sign out**.
3. Give client apps the separate `MODELDOCK_API_KEY`. Anyone with this key can access **all shared files**, including files downloaded from private repositories.

**Keep startup logs private.** Generated keys appear in plain text and change on restart. ModelDock does not save them in the catalog or write them to `.env`. After a restart, sign in again and update any apps using generated keys.

### Keep your keys across restarts

Set two different secret values for `MODELDOCK_ADMIN_KEY` and `MODELDOCK_API_KEY` before starting the app. For the standalone app, use environment variables. With Docker Compose, put both values in `.env` next to `docker-compose.yml`.

On systems with OpenSSL, this optional command creates a new `.env` with two random keys. It leaves an existing file untouched.

```sh
if [ ! -e .env ]; then
  (umask 077
   set -eC
   admin=$(openssl rand -hex 32)
   client=$(openssl rand -hex 32)
   printf 'MODELDOCK_ADMIN_KEY=%s\nMODELDOCK_API_KEY=%s\n' "$admin" "$client" > .env)
fi
```

Run `docker compose up -d` after changing `.env`. Keep the file private.

## Using the web interface

### Find and download files

1. Open **Catalog** and search for a model or organization. Results show up to 30 repositories ordered by download count. **GGUF only** filters repositories. A matching repository can still contain other file formats.
2. Open a repository and filter its files by name. Select individual files or use **Select visible**. Changing the filter keeps your previous selections in that repository. Files already in the library or queue are marked and cannot be added twice.
3. Check the total download size and license terms. For split models, select every part of the same variant. You can queue up to 500 files at once.
4. Keep the default folder `library` or enter a relative folder such as `chat/gguf`. Choose whether to **Install updates automatically**, then select **Download**.

For gated models, request access on Hugging Face first. Set `HF_ACCESS_TOKEN` to a token from the authorized account and restart ModelDock.

### Manage and share your files

**Library** shows the storage location, file paths, sizes and download progress. ModelDock processes downloads and imports one at a time. Choose **Pause** to stop a queued or active download, or **Resume** to continue a paused or failed download.

When a file shows **Available locally**, you can copy any of the following values.

| Action | When to use it |
| --- | --- |
| **Latest URL** | Follow the current local copy as ModelDock installs updates. The link uses `/resolve/main/`. |
| **Revision URL** | Request a specific commit. The link stops working when that revision is replaced. |
| **SHA-256** | Compare another copy of the file with the original download. |

For a protected download, send your ModelDock API key as a bearer token. In a shell with `MODELDOCK_API_KEY` set, replace the placeholder with a URL copied from **Library**.

```sh
curl --fail --remote-name -H "Authorization: Bearer $MODELDOCK_API_KEY" '<copied-file-url>'
```

### Connect Ollama or Strata

**Library** lists downloaded files. **API & models** lists models that a connected server can run. Downloading a file alone does not make it available for chat.

- **Ollama** — The standalone app uses `http://127.0.0.1:11434` by default. With Docker, set `OLLAMA_URL` to an address reachable from the container. Set it to an empty string to disable Ollama.
- **Strata** — Set `STRATA_URL` to your Strata server, for example `http://127.0.0.1:8080` for a standalone app on the same machine. Set `STRATA_API_KEY` if required. Choose the active model in Strata.

Enter backend URLs **without** `/v1`. Restart ModelDock after changing the settings. In **API & models**, choose **Refresh** and copy the exact model ID for your [client](#clients). Keep the `strata/` prefix on Strata IDs. ModelDock uses it to choose the server and removes it when forwarding the request. Streaming responses pass through to your client.

### Import a GGUF model into Ollama

1. Connect Ollama and open **Library**. Choose **Import into Ollama** on a compatible, complete single-file GGUF model.
2. Enter an unused model name and select **Start import**. Ollama stores a separate copy, so allow enough free space for both.
3. Open **API & models** and select **Refresh** to find the imported model ID.

You can share split GGUF files, projection files such as `mmproj` and Safetensors as downloads. The import wizard supports complete single-file GGUF models only. Architecture, chat templates and tool support depend on the model and runtime. See [Ollama model creation](https://docs.ollama.com/api/create) and [OpenAI compatibility](https://docs.ollama.com/api/openai-compatibility) for details.

### Language

Use the globe on the sign-in screen or in the header to switch languages. **Automatic** follows the browser’s ordered language preferences. It also checks the language exposed by the browser’s internationalization settings, which may reflect the operating system. A website cannot read an OS language the browser does not expose. If none of the available preferences match, ModelDock uses English.

Regional variants use a matching translation while retaining the regional format for numbers and dates in automatic mode. For example, `de-CH` uses German text and Swiss formatting. Chinese uses the requested writing system or the regional default. Arabic, Hebrew, and Persian use a right-to-left layout. Model IDs, URLs, and paths keep their original text direction.

Choose a language explicitly to override detection. ModelDock remembers the choice in this browser for the current address and synchronizes open tabs. Select **Automatic** to resume following the browser. Switching languages preserves the current search, file selection, and appearance.

The 30 interface options cover Arabic, Bengali, Chinese (Simplified and Traditional), Czech, Danish, Dutch, English, Finnish, French, German, Greek, Hebrew, Hindi, Indonesian, Italian, Japanese, Korean, Norwegian Bokmål, Persian, Polish, Portuguese, Romanian, Russian, Spanish, Swedish, Thai, Turkish, Ukrainian, and Vietnamese. All translations are embedded in the application. The CLI, server logs, API messages, and technical diagnostics remain in English. Model names and third-party messages are displayed as supplied.

### Appearance

Choose **Appearance** in the header or use the half-filled circle on the sign-in screen. **System** follows your browser’s color scheme and responds to changes while the page is open. Select **Light** or **Dark** to override it. Available accent colors are Green, Blue, Purple, Teal, Orange, and Pink.

The browser remembers your settings for this server address and syncs them across open tabs. **Reset** restores System mode and the green accent.

## Storage and backups

By default, the standalone app stores files in `./models` relative to the folder where you started it. Docker Compose maps `./models` on the host to `/models` in the container. Set `MODELDOCK_DATA` to choose a different location. Give each instance its own writable folder.

| Location inside the data folder | Contents |
| --- | --- |
| `<folder>/<owner>/<repo>/<commit>/<file>` | Completed files from the selected Hugging Face revision |
| `.modeldock.json` | Catalog with relative file paths, download status and update preferences |
| `.partial/` | Incomplete downloads that can be resumed |

The browser remembers the last destination folder you used. Changing `library` in **Catalog** affects new downloads only. Use simple ASCII names without a leading dot. Updates keep the original folder for each file.

**To move or back up your library**, stop ModelDock and copy the entire data folder, including hidden files. To use the copy, point `MODELDOCK_DATA` at the new location and restart ModelDock. Keep the subfolder names and layout intact. Renaming a folder on disk leaves the stored paths pointing to the old location.

## Updates

ModelDock checks available files against each Hugging Face repository’s default branch at startup and every 24 hours. The schedule runs with the web interface closed. Set `MODELDOCK_CHECK_INTERVAL=6h` to check every six hours or `MODELDOCK_CHECK_INTERVAL=0` to disable scheduled online checks. Local GGUF validation stays active.

- **Library → Check now** checks all available files and shows the time, new revision, and any errors for each file.
- **Update now** replaces the selected file once.
- **Install updates automatically** is off by default. Enable it per file or for a new download selection. ModelDock saves the choice across restarts. Enabling it when an update is available immediately queues that revision.
- Use the [file links in Library](#manage-and-share-your-files) to follow updates or request a particular revision.

ModelDock tracks each file by its repository path and compares the LFS SHA-256 or Git blob ID. Changing a README alone does not trigger a download of unchanged weights. ModelDock reports removed or renamed files and never selects another quantization or model family on its own.

Allow enough disk space for both versions. ModelDock downloads the selected revision to a separate file, validates it, and saves the new catalog entry before removing the previous file. If the download or validation fails, the previous version stays available. A commit-specific URL always refers to its original revision.

**Updates apply to individual files.** Shards and model packs may temporarily contain mixed revisions. Check all parts before using them. Copies already imported into Ollama and models running in Strata remain unchanged. To use the new version, import it under an unused name or activate the matching Strata pack.

## GGUF validation

ModelDock checks the size of each download and compares its SHA-256 checksum with the Hugging Face LFS checksum when available. Only completed files that pass the checks become available.

ModelDock also validates `.gguf` files locally without running model code or loading weights for inference. The checks follow the byte-range approach in [gguf-check](https://github.com/nicremo/gguf-check), the [GGUF specification](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md), and the [GGML block sizes](https://github.com/ggml-org/llama.cpp/blob/master/gguf-py/gguf/constants.py).

- ModelDock checks the signature, version (v2 or v3), metadata lengths, dimensions, block sizes, tensor positions, and expected end of file. It rejects unsupported types and files it cannot validate.
- Only the required zero padding is allowed between the header and data or between tensors. A file may end immediately after the last tensor or after complete zero padding to the next alignment boundary. Truncated data, extra gaps, and appended bytes fail validation.
- ModelDock checks each download before publication, existing catalog entries in the background at startup, files during update checks, and files before serving them or importing them into Ollama. Startup does not wait for large libraries to finish validation. ModelDock blocks access to invalid local files and leaves them on disk. After fixing a file, select **Check now**.

These checks detect unexpected bytes outside declared data regions. They do not analyze the meaning of model weights, inspect chat templates, or scan the host for malware. ModelDock calculates the content hash during download. Later structural checks skip rereading the complete weights. A valid structure alone does not guarantee that a file is trustworthy.

## Clients

Replace `https://modeldock.example` with your server address. For a direct local connection, use `http://127.0.0.1:8787`. Enter your ModelDock API key and copy the model ID from **API & models**. If the list is empty, [connect a server and load a model](#connect-ollama-or-strata).

| Client | Configuration |
| --- | --- |
| OpenAI-compatible apps and SDKs | Set the base URL to `https://modeldock.example/v1`, supply `MODELDOCK_API_KEY`, and select an ID from `GET /v1/models`. |
| VS Code | In the [Language Models editor](https://code.visualstudio.com/docs/agent-customization/model-providers), select **Add Models → Custom Endpoint → Chat Completions**. Enter `https://modeldock.example/v1/chat/completions`, the API key, and the model ID. Choose a model with tool support for agents. |
| Ollama client | For a local instance explicitly started with `MODELDOCK_PUBLIC_API=true`, set `OLLAMA_HOST=http://127.0.0.1:8787` and run `ollama list` or `ollama run <imported-name>`. Protected endpoints require a bearer header. The proxy excludes pull, delete, push, and other management operations. |
| Strata 0.2.29 | Strata runs as a separate backend with one active model. Connect it using `STRATA_URL`. Switch packs in Strata. |

### OpenCode

For the [OpenCode V2 provider format](https://opencode.ai/docs/providers/), add the following settings to `opencode.jsonc`. Replace `https://modeldock.example` with your server address and `coder:latest` with the exact model ID shown in **API & models**. Set `MODELDOCK_API_KEY` in the environment where you start OpenCode. The example uses `coder` as a local alias.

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

For Qwen4 models in Strata 0.2.29, you can use ModelDock as an additional download source with `STRATA_QWEN4_SOURCE`. If filenames and checksums match the pack exactly, set the base URL to `https://modeldock.example/<owner>/<repo>/resolve/<commit>` and append a subdirectory if needed. Strata adds the filenames.

Make sure the downloader can access those files. If necessary, restrict reverse proxy access to that path and the Strata host. Never send ModelDock keys to external servers as Hugging Face tokens. Other sources can remain active in Strata. Strata requires files that match its pack format.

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

Leave `MODELDOCK_ADMIN_KEY` and `MODELDOCK_API_KEY` empty to generate [session keys](#access-keys). The optional `HF_ACCESS_TOKEN` and `STRATA_API_KEY` default to empty. Inside Docker, use backend URLs reachable from the container. For example, use `http://host.docker.internal:11434` only if the container can resolve that hostname and Ollama accepts connections on that address. Inside a container, `127.0.0.1` points to the container itself.

### Docker Compose settings

| Variable in `.env` | Default | Purpose |
| --- | --- | --- |
| `MODELDOCK_DATA` | `./models` | Writable storage directory on the host |
| `MODELDOCK_CONTAINER_DATA` | `/models` | Mount destination and value of `MODELDOCK_DATA` inside the container |
| `MODELDOCK_UID` / `MODELDOCK_GID` | `1000` / `1000` | User and group that own the storage directory |
| `MODELDOCK_PORTS` | Same port on host and container | Optional override for Docker's port mapping |

For example, set `MODELDOCK_PORT=9000` to listen on port 9000 and publish it on the host. Keep `MODELDOCK_LISTEN=0.0.0.0` inside Docker so forwarded traffic reaches the container. To limit access to the host, set `MODELDOCK_PORTS=127.0.0.1:9000:9000`.

Older combined addresses such as `MODELDOCK_LISTEN=0.0.0.0:8787` still work. The embedded port takes precedence over `MODELDOCK_PORT`. When migrating, remove the port from `MODELDOCK_LISTEN` and remove any fixed `MODELDOCK_PORTS` mapping to let Compose follow `MODELDOCK_PORT`.

## LAN access

To use the standalone app from another device, set `MODELDOCK_LISTEN=0.0.0.0` before startup. On the other device, open `http://<server-address>:8787` or your HTTPS proxy address. For persistent LAN access, configure both keys in advance. Reserve the admin key for the web interface and management API. The client key grants inference and access to **all published files**, including private files you downloaded with permission.

This Linux example connects to both servers on the same machine. Replace the key placeholders and choose a writable storage folder.

```sh
export MODELDOCK_ADMIN_KEY='<admin-key>'
export MODELDOCK_API_KEY='<client-key>'
export STRATA_API_KEY='<strata-key>'
export MODELDOCK_LISTEN=0.0.0.0
export MODELDOCK_PORT=8787
export MODELDOCK_DATA=/srv/modeldock
export OLLAMA_URL=http://127.0.0.1:11434
export STRATA_URL=http://127.0.0.1:8080
./modeldock-linux-amd64
```

For file serving alone, set `OLLAMA_URL` and `STRATA_URL` to empty strings. ModelDock serves HTTP. For network access, use HTTPS on a reverse proxy, forward the `Authorization` header, disable response buffering for streams, and allow long-running requests. Configure both keys behind a proxy even when the service binds to loopback.

Setting `MODELDOCK_PUBLIC_API=true` allows anyone who can reach the server to access files and inference without a token. Management always requires the admin key. For clients that cannot set authorization headers, consider a local reverse proxy with restricted access.

## HTTP API

Set `MODELDOCK_API_KEY` in your shell to the client key from [Access keys](#access-keys). The first command after `BASE` lists available models. Replace `coder:latest` in the second command with one of the returned IDs to stream a chat response.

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

The local Hub API supports a subset of [Hugging Face Hub operations](https://huggingface.co/docs/hub/api). Only selected files are downloaded. Missing files return HTTP 404. Clients that require additional Hub operations may need to connect to Hugging Face directly.

### Management API

You can automate the same actions as in the web interface. Send `MODELDOCK_ADMIN_KEY` as a bearer token and use JSON for POST requests. Use the `id` from `GET /manage/state` wherever a route contains `{id}`.

For example, start a check and then read its progress.

```sh
BASE=http://127.0.0.1:8787
curl -H "Authorization: Bearer $MODELDOCK_ADMIN_KEY" -H 'Content-Type: application/json' -d '{}' "$BASE/manage/check"
curl -H "Authorization: Bearer $MODELDOCK_ADMIN_KEY" "$BASE/manage/state"
```

| Request | Input or response |
| --- | --- |
| `GET /manage/search?q=qwen&gguf=1` | Searches Hugging Face with an optional GGUF filter. |
| `GET /manage/files?repo=org/name` | Returns `sha` and `siblings` for selection. |
| `POST /manage/downloads` | `{"repo":"org/name","revision":"<sha>","folder":"llm","files":["model.gguf"],"autoUpdate":false}` |
| `GET /manage/state` | Returns the storage root, configured backends, and jobs. |
| `POST /manage/check` | Send `{}` to start a background check. The state endpoint reports `checking` and each file’s `checkedAt` and `verifiedAt` in Unix seconds, plus `next`, `blocked`, and `checkError`. |
| `POST /manage/jobs/{id}/auto` | `{"enabled":true}` or `{"enabled":false}` |
| `POST /manage/jobs/{id}/update` | Send `{}` to install the last detected revision. |
| `POST /manage/jobs/{id}/pause` or `POST /manage/jobs/{id}/retry` | Send `{}` to pause or resume a download. |
| `POST /manage/jobs/{id}/import` | `{"model":"coder"}` |

## Troubleshooting

| What you see | What to check |
| --- | --- |
| Sign-in fails after a restart | Use the most recent admin key. If ModelDock generated it, check the latest startup log. |
| A file URL returns HTTP 401 | Supply the API key in the `Authorization: Bearer <key>` header. A browser opening a copied link directly usually omits this header. |
| A revision link returns HTTP 404 | Check whether the file is available in **Library**. Copy **Latest URL** if an update replaced the previous revision. |
| A download fails | Check free space, write access to the data folder and Hugging Face permissions. Select **Resume** to retry. |
| A file is **Blocked** | Check the error beside the file. Restore the correct file at the path shown and select **Check now**. |
| **API & models** is empty or a server is offline | Confirm that Ollama or Strata is running and has a model loaded. Check the server URL, any required Strata key and connectivity from the container. Choose **Refresh**. |
