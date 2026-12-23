# Laptop standard

Kept by the developers. Every studio laptop runs Debian 13.

## Tools

| Tool | What we use it for |
|---|---|
| gh | pull requests, and cloning the exhibit repositories |
| node | building the exhibits (the current LTS) |
| pnpm | the exhibits' packages |
| uv | the Python scripts that prepare audio and captions |
| yq | editing exhibit manifests, which are YAML |
| tree | listing asset folders for the fabricator |

How they are installed is up to whoever does it, as long as they work in a
new terminal and can be updated later.

## What the standard build sets

The build adds one block to the end of each account's `~/.bashrc`:

```sh
# >>> larkmoor standard build
export EXHIBIT_ASSETS=/srv/studio/assets
umask 002
# <<< larkmoor standard build
```

The exhibits read `EXHIBIT_ASSETS` when they start. Without it they show a
black screen and no error.
