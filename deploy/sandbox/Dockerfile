# Build this trusted image separately; no package installation occurs in a guest.
FROM ubuntu:22.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ffmpeg ca-certificates && rm -rf /var/lib/apt/lists/*
COPY sandboxd /opt/orafo/sandboxd
RUN mkdir -p /input /output /work && chmod 755 /opt/orafo/sandboxd
# The OCI spec chooses UID 65532 and an entirely closed environment.
ENTRYPOINT ["/opt/orafo/sandboxd", "--guest-media-inspect"]
