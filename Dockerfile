# Redivisor runtime image.
#
# goreleaser already produced the binary (with the web bundle embedded
# via go:embed) for the target arch before invoking `docker build`.
# This Dockerfile therefore does NOT compile anything — it just lifts
# the binary into a minimal base.
#
# We use distroless static so the resulting image is small (~25–30 MB
# compressed), has no shell to attack-surface, and runs as a
# non-root user (uid 65532).
FROM gcr.io/distroless/static-debian12:nonroot

# Metadata. goreleaser also injects OCI labels via build_flag_templates;
# these are static fallbacks for hand-built images.
LABEL org.opencontainers.image.title="redivisor" \
      org.opencontainers.image.description="Open-source Redis management and backup dashboard" \
      org.opencontainers.image.source="https://github.com/lee101570/redivisor" \
      org.opencontainers.image.licenses="Apache-2.0"

# goreleaser drops the per-arch binary at the build context root.
COPY redivisor /usr/local/bin/redivisor

# Default working directory. The Helm chart mounts a PVC over
# /var/lib/redivisor; for ad-hoc docker run usage you'll want to
# bind-mount your own volume.
WORKDIR /var/lib/redivisor

EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/usr/local/bin/redivisor"]
CMD ["serve", \
     "--addr=:8080", \
     "--data-dir=/var/lib/redivisor", \
     "--backup-dir=/var/lib/redivisor/backups"]
