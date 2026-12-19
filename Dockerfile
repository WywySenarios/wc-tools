# syntax=docker/dockerfile:1

# Shared runtime library for every tool module.
FROM golang:1.27.3-alpine AS base
WORKDIR /src
COPY src/shared ./src/shared

# One stage per tool: editing a tool only invalidates its own stage.
FROM base AS tool-bash
COPY src/bash ./src/bash
COPY manifests/bash.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/bash && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/bash .

FROM base AS tool-edit
COPY src/edit ./src/edit
COPY manifests/edit.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/edit && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/edit .

FROM base AS tool-glob
COPY src/glob ./src/glob
COPY manifests/glob.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/glob && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/glob .

FROM base AS tool-grep
COPY src/grep ./src/grep
COPY manifests/grep.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/grep && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/grep .

FROM base AS tool-read
COPY src/read ./src/read
COPY manifests/read.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/read && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/read .

FROM base AS tool-skill
COPY src/skill ./src/skill
COPY manifests/skill.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/skill && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/skill .

FROM base AS tool-write
COPY src/write ./src/write
COPY manifests/write.yaml /out/tools/manifests/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd src/write && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/tools/write .

FROM scratch AS tools
COPY --from=tool-bash /out/tools /tools
COPY --from=tool-edit /out/tools /tools
COPY --from=tool-glob /out/tools /tools
COPY --from=tool-grep /out/tools /tools
COPY --from=tool-read /out/tools /tools
COPY --from=tool-skill /out/tools /tools
COPY --from=tool-write /out/tools /tools
