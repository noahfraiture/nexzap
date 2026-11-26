FROM rust:1.86.0-slim-bookworm@sha256:57d415bbd61ce11e2d5f73de068103c7bd9f3188dc132c97cef4a8f62989e944
WORKDIR /workspace
COPY warmup/. .
RUN cargo test --offline
CMD ["cargo", "test", "--offline"]
