# ClusterFuzzLite only reads a file with this name.
FROM gcr.io/oss-fuzz-base/base-builder-go:v1@sha256:ae0f88057e6e43e8dba06f9e78e89ad10005ff6db5893f14eba61a26110272d7
COPY . $SRC/phemera
WORKDIR $SRC/phemera
COPY .clusterfuzzlite/build.sh $SRC/
