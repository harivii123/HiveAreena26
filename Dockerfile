# The ladder builds this image from the repository root
# (git archive <tag> | docker build -) and runs it with no arguments:
# the agent reads ARENA_HOST, ARENA_GAME_ID and ARENA_NAME.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY gameHostRepo/go.mod gameHostRepo/go.sum ./gameHostRepo/
COPY gameHostRepo/arena ./gameHostRepo/arena
COPY bot ./bot
COPY agent ./agent
COPY cmd/agent ./cmd/agent
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /agent ./cmd/agent

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /agent /agent
ENTRYPOINT ["/agent"]
