# The dandori binary on a distroless base. CI builds it first (ci.yml's image job): the
# build context is a folder holding only that.
FROM gcr.io/distroless/static-debian12:nonroot
COPY dandori /dandori
ENV DANDORI_ADDR=0.0.0.0:8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=60s --retries=3 CMD ["/dandori", "healthcheck"]
ENTRYPOINT ["/dandori"]
