# Test-only image of the official arena server (gameHostRepo/Dockerfile), built
# by scripts/ladder_test.sh from the context gameHostRepo, with two changes:
# no git revision step (our copy of the official repository has no .git), and
# Go modules come from a cache prepared on the host (named build context
# "modcache"), so that the build needs no network. No tzdata: log times in UTC.
FROM golang:1.26 AS build
WORKDIR /src
COPY --from=modcache . /go/pkg/mod
ENV GOPROXY=off GOFLAGS=-mod=mod
COPY go.mod go.sum ./
COPY arena ./arena
COPY server ./server
RUN CGO_ENABLED=0 go build -C server -buildvcs=false -o /server .

FROM alpine:3.22
WORKDIR /app
COPY --from=build /server server/server
EXPOSE 8080
CMD ["server/server", "-p", "8080"]
