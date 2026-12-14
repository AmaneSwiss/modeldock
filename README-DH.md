# ModelDock

Download selected Hugging Face models, validate GGUF files, and serve them on your network through a multilingual web UI. Connect Ollama or Strata to proxy inference requests through an OpenAI-compatible API. The image runs on **Linux AMD64 and ARM64**.

[GitHub](https://github.com/AmaneSwiss/modeldock) · [Image tags](https://hub.docker.com/r/amaneswiss/modeldock/tags)

Choose one of the following examples. Both use the same container name and persistent volume.

## Docker run

```sh
docker run -d \
  --name modeldock \
  --restart unless-stopped \
  --read-only \
  --add-host host.docker.internal:host-gateway \
  -p 127.0.0.1:8787:8787 \
  -v modeldock-data:/models \
  amaneswiss/modeldock:latest
```

## Docker Compose

Alternatively, save this as `compose.yaml` and run `docker compose up -d`. An optional `.env` file next to `compose.yaml` can override the defaults.

```yaml
services:
  modeldock:
    image: amaneswiss/modeldock:latest
    container_name: modeldock
    restart: unless-stopped
    read_only: true
    extra_hosts:
      - "host.docker.internal:host-gateway"
    ports:
      - "127.0.0.1:${MODELDOCK_PORT:-8787}:${MODELDOCK_PORT:-8787}"
    volumes:
      - modeldock-data:/models
    environment:
      MODELDOCK_LISTEN: "${MODELDOCK_LISTEN:-0.0.0.0}"
      MODELDOCK_PORT: "${MODELDOCK_PORT:-8787}"
      MODELDOCK_ADMIN_KEY: "${MODELDOCK_ADMIN_KEY:-}"
      MODELDOCK_API_KEY: "${MODELDOCK_API_KEY:-}"
      MODELDOCK_PUBLIC_API: "${MODELDOCK_PUBLIC_API:-false}"
      MODELDOCK_CHECK_INTERVAL: "${MODELDOCK_CHECK_INTERVAL:-24h}"
      HF_ACCESS_TOKEN: "${HF_ACCESS_TOKEN:-}"
      OLLAMA_URL: "${OLLAMA_URL:-}"
      STRATA_URL: "${STRATA_URL:-}"
      STRATA_API_KEY: "${STRATA_API_KEY:-}"

volumes:
  modeldock-data:
    name: modeldock-data
```

## First sign-in

Run `docker logs modeldock` and open [http://127.0.0.1:8787](http://127.0.0.1:8787). Sign in with the value of `MODELDOCK_ADMIN_KEY`. Use `MODELDOCK_API_KEY` for clients at `http://127.0.0.1:8787/v1`.

**Keep startup logs private.** ModelDock generates and logs each missing key on every start. To keep keys across restarts, set two distinct values in your Compose `.env` file or pass them to `docker run` with `--env-file`.

## Storage and networking

- **Storage** — The `modeldock-data` volume persists downloads and the catalog at `/models`. For a bind mount, use `/path/on/host:/models` and give UID/GID `1000:1000` write access. If you change `MODELDOCK_DATA`, update the mount destination too.
- **LAN access** — Both examples publish the port on the Docker host's loopback interface. To allow LAN access, replace `127.0.0.1` in the port mapping with the host's LAN IP. Keep `MODELDOCK_LISTEN=0.0.0.0` inside the container.
- **Backends** — To use Ollama running on the host, set `OLLAMA_URL=http://host.docker.internal:11434`. For a Strata service on the same Docker network, use `STRATA_URL=http://strata:8080` and set `STRATA_API_KEY` if required. Use reachable URLs without `/v1`.

## Optional settings

| Variable | Default | Purpose |
| --- | --- | --- |
| `MODELDOCK_CHECK_INTERVAL` | `24h` | Check for model updates. Set to `0` to disable scheduled checks. |
| `HF_ACCESS_TOKEN` | Empty | Download private or gated models your account can access. |
| `MODELDOCK_PUBLIC_API` | `false` | Set to `true` to allow unauthenticated file access and inference. Management still requires the admin key. |

## Update the container

For Compose, run `docker compose up -d --pull always`. For Docker run, pull the new image, stop and remove the old container, then repeat the original run command with the same volume and settings.

Use `latest` for the current image or select a specific [application build](https://hub.docker.com/r/amaneswiss/modeldock/tags), such as `amaneswiss/modeldock:build-42`. Docker-only rebuilds can update that tag with the same application binaries. Pin the image by digest for an exact image version.
