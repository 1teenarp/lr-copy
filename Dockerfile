# syntax=docker/dockerfile:1
# Multi-stage build: compile lr-copy, then run in a minimal Alpine image.

FROM golang:1.23-alpine AS build
WORKDIR /src

# Cache module downloads first.
COPY go.mod go.sum ./
RUN go mod download

# Build from the repo source (this Dockerfile lives in the repo).
COPY . .
ARG GIT_REF
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/lr-copy .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/lr-copy /usr/local/bin/lr-copy

# Serve mode by default; override command/args in compose or the template.
EXPOSE 8080
ENTRYPOINT ["lr-copy"]
CMD ["serve", "--listen", ":8080"]
