# wc-tools

WywyCode's tool monorepo: the 8 default tools, each a Go module producing static binaries
that share the `wc-tools/shared` runtime lib, plus per-tool manifests. wc-tools is a git
submodule of the wc meta repo; its deployment contract is its `Dockerfile`, which builds
the tool tree into the pod image at `/home/wc/tools/` (decision 112).

## Tools

| Tool      | Purpose                                                                        |
| --------- | ------------------------------------------------------------------------------ |
| `read`    | Print a file's contents, optionally paged (offset / line / byte limits)        |
| `write`   | Create or overwrite a file, then run configured formatters                     |
| `edit`    | Exact search/replace edit, then run configured formatters                      |
| `bash`    | Execute a shell command, surfacing exit code                                   |
| `grep`    | Search files with a Go regexp, skipping gitignored paths and binaries          |
| `glob`    | Find files by doublestar glob pattern, newest first, skipping gitignored paths |
| `skill`   | Resolve skills from `$XDG_CONFIG_HOME/wc/skills`                               |
| `compact` | Mark older session messages dead via the harness `POST /set-active`            |

## Deployment

`Dockerfile` builds the tool tree into a local `scratch` image (`wc-tools:dev`), with one build stage per tool:

- `/tools/<name>` executables
- `/tools/manifests/<name>.yaml`

```sh
docker build -t wc-tools:dev .
```

The wc meta repo's Makefile builds this image and copies `/tools` into `wc-harness:dev` at `/home/wc/tools`.
