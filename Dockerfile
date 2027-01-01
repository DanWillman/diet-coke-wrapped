# syntax=docker/dockerfile:1

# --- web: build the Svelte app to static files ---
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

# --- go: build one static binary with the web app embedded ---
FROM golang:1.26-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/dcw ./cmd/dcw \
 && mkdir -p /out/data

# --- final: minimal, non-root, no shell ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/dcw /dcw
# A named volume mounted here inherits this ownership (uid 65532).
COPY --from=go --chown=65532:65532 /out/data /data
USER 65532:65532
ENV DCW_DATA_DIR=/data DCW_PORT=8080
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/dcw", "healthcheck"]
ENTRYPOINT ["/dcw"]
CMD ["serve"]
