# The build context is a folder holding only the binary, which ci.yml's image job builds.
FROM gcr.io/distroless/static-debian12:nonroot
COPY dandori /dandori
ENV DANDORI_ADDR=0.0.0.0:8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=60s --retries=3 CMD ["/dandori", "healthcheck"]
ENTRYPOINT ["/dandori"]
