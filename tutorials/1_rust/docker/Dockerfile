FROM rust:1.86.0-slim-bookworm
WORKDIR /workspace
COPY warmup/. .
RUN cargo test --offline
CMD ["cargo", "test", "--offline"]
