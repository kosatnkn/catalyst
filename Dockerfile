# Building
FROM golang:1.26-alpine3.24 AS builder

# install git (required for go modules / metadata scripts)
RUN apk add --no-cache git

# define working directory
WORKDIR /opt/app

# copy go.mod first to enable caching
COPY ./go.mod ./go.sum ./
RUN go mod download

# copy source from current dir to working dir
COPY . .

# update metadata and build
# NOTE:
#   CGO_ENABLED=0   build a fully static binary that does not depend on the C library of the base image
#   -trimpath       remove local file system paths from the binary (reproducible builds, no leaked build paths)
#   -ldflags=-s -w  strip the symbol table and DWARF debug info for a smaller binary
#                   (stack traces and pprof profiles still show function names, but a debugger can not be attached)
RUN chmod +x ./metadata/set_metadata.sh \
  && sh ./metadata/set_metadata.sh $(pwd) \
  && CGO_ENABLED=0 go build -v -trimpath -ldflags="-s -w" -o main .

# Running
FROM alpine:3.24 AS runner

WORKDIR /opt/

COPY --from=builder /opt/app/main .

# run as an unprivileged user instead of root
# NOTE:
#   - a numeric UID lets Kubernetes verify `runAsNonRoot` without the user existing in /etc/passwd
#   - 65532 is the conventional `nonroot` user (from Google's distroless images). A high UID like this is
#     very unlikely to match a real user on the host, unlike 1000 which is usually the first human account.
#     Since Docker does not remap UIDs by default, a container running as 1000 would share that host user's
#     file permissions on mounted volumes or after a container escape.
#   - files bind mounted in to the container (ex: config.yaml) must be readable by this UID
USER 65532:65532

# inform exposed ports
EXPOSE 8000

CMD ["./main"]
