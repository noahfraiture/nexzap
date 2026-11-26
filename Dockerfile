FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY templates ./templates
RUN CGO_ENABLED=0 go build -trimpath -o /out/nexzap ./cmd/nexzap

FROM alpine:3.23
WORKDIR /app
COPY --from=build /out/nexzap /usr/local/bin/nexzap
COPY internal/db/migrations ./migrations
COPY tutorials ./tutorials
COPY static ./static
ENV ENV=prod MIGRATIONS_PATH=file:///app/migrations TUTORIALS_PATH=/app/tutorials
ARG NEXZAP_GO_IMAGE
ARG NEXZAP_RUST_IMAGE
ENV NEXZAP_GO_IMAGE=${NEXZAP_GO_IMAGE} NEXZAP_RUST_IMAGE=${NEXZAP_RUST_IMAGE}
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["nexzap"]
