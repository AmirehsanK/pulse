FROM postgres:17-alpine AS demo-db
COPY migrations/ /opt/pulse/migrations/
RUN printf '%s\n' '\ir /opt/pulse/migrations/apply.sql' > /docker-entrypoint-initdb.d/pulse.sql

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY contracts/ contracts/
COPY tests/ tests/
ENV CGO_ENABLED=0
RUN go build -trimpath -o /out/ ./cmd/... ./tests/webhook && \
    go test -trimpath -c -o /out/outage.test ./tests/outage

FROM alpine:3.23 AS demo
COPY --from=build /out/ /usr/local/bin/
USER 65532:65532
