# ── Stage 1: Build ────────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

WORKDIR /app

# Copy module files first for layer caching
COPY go.mod ./
COPY main.go ./

# Download deps and tidy (generates go.sum)
RUN go mod tidy && go mod download

# Build a static binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o ssh-cv .

# ── Stage 2: Runtime ──────────────────────────────────────────────────────────
FROM alpine:3.20

RUN adduser -D -s /bin/sh cv

COPY --from=builder /app/ssh-cv /usr/local/bin/ssh-cv

# Create data dir owned by cv BEFORE declaring the volume so Docker
# copies the ownership/permissions into any named volume on first use
RUN mkdir -p /data && chown cv:cv /data && chmod 700 /data

VOLUME ["/data"]

EXPOSE 2222

USER cv

ENV SSH_HOST_KEY=/data/id_ed25519

CMD ["ssh-cv"]
