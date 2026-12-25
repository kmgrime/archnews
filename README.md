```
    _             _     _   _
   / \   _ __ ___| |__ | \ | | _____      _____
  / _ \ | '__/ __| '_ \|  \| |/ _ \ \ /\ / / __|
 / ___ \| | | (__| | | | |\  |  __/\ V  V /\__ \
/_/   \_\_|  \___|_| |_|_| \_|\___| \_/\_/ |___/
            A r c h  L i n u x  N e w s
```

[![CI](https://img.shields.io/github/actions/workflow/status/kmgrime/archnews/ci.yml?branch=main)](https://github.com/kmgrime/archnews/actions/workflows/ci.yml)

A small, polished terminal reader for Arch Linux news, built with Go and Charm.
Browse the 100 latest stories, load the full archive on demand, search titles, and
read articles without leaving your terminal.

## Build and run

Requires Go 1.26 or newer.

```sh
CGO_ENABLED=0 go build -o archnews .
./archnews
```

The build creates a self-contained `./archnews` executable. Use `./archnews --version`
to print its version. Network access is needed to fetch the latest stories and their full text.

## Releases

You choose and bump release versions manually; the workflow never increments
the version for you. Start at `v1.0.0`, then push each semantic version tag to
start a release:

```sh
git tag v1.0.0
git push origin v1.0.0
```

GitHub Actions builds static Linux binaries for amd64 and arm64, packages them,
generates `SHA256SUMS`, and publishes a GitHub Release. The release tag is
embedded in each binary and shown by `--version`.

## Keys

| Key | Action |
| --- | --- |
| `j` / `k`, `↓` / `↑` | Move through stories or scroll the article |
| `Enter` | Open a story or activate **Load all articles** |
| `Esc` | Return to the story list or cancel search |
| `/` | Search loaded article titles and authors |
| `gg` / `G` | Jump to the top / bottom |
| `Ctrl+D` / `Ctrl+U` | Half-page down / up |
| `r` | Refresh the latest 100 stories |
| `q` | Quit |

## Development

```sh
go test ./...
CGO_ENABLED=0 go build -o archnews .
```
