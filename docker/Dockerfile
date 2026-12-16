# Build image for offbox's golden Fedora VM image.
#
# Usage:
#   docker build -f docker/Dockerfile -t offbox-builder:local .
#   docker run --rm --device /dev/kvm \
#     -v "$PWD/.cache:/opt/offbox/.cache" \
#     -v "$PWD/.state:/opt/offbox/.state" \
#     offbox-builder:local build --force
#
# Or simply: ./offbox build --docker [--force]
#
# The builder VM is launched with qemu-system-x86_64 (KVM) inside the container
# using user-mode networking, so no libvirt or privileged networking is needed.

FROM registry.fedoraproject.org/fedora-minimal:44 AS gobuild

RUN dnf -y --setopt=install_weak_deps=False install \
      golang ca-certificates findutils && \
    dnf clean all

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/offbox ./cmd/offbox && \
    CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/offbox-net-helper ./cmd/offbox-net-helper

FROM registry.fedoraproject.org/fedora-minimal:44 AS builder

RUN dnf -y --setopt=install_weak_deps=False install \
      qemu-system-x86-core qemu-img genisoimage \
      guestfs-tools libguestfs-appliance supermin \
      curl tar ca-certificates findutils gawk coreutils util-linux bash \
      shadow-utils && \
    dnf clean all

COPY --from=gobuild /out/offbox /usr/local/bin/offbox
COPY --from=gobuild /out/offbox-net-helper /usr/local/bin/offbox-net-helper
COPY provision /opt/offbox/provision
COPY scripts/download-fedora-image.sh /opt/offbox/scripts/download-fedora-image.sh

RUN chmod +x /opt/offbox/scripts/download-fedora-image.sh && \
    mkdir -p /opt/offbox/.cache /opt/offbox/.state && \
    chmod 0777 /opt/offbox/.cache /opt/offbox/.state

ENV OFFBOX_ROOT=/opt/offbox \
    HOME=/tmp

WORKDIR /opt/offbox
ENTRYPOINT ["/usr/local/bin/offbox"]
CMD ["--help"]
