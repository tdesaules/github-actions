FROM docker.io/library/alpine:3.23@sha256:f3d55900449227ae9e237ede521e7b665d53a253b42065ba90b9db9275e198ad AS build
RUN apk add --no-cache go=1.25.10-r0
WORKDIR /src
RUN case "$(uname -m)" in \
      x86_64) sha=73657a111819a30c47c08352896796f23d64e4eb2b3ed39b6d32149241566fc5 ;; \
      aarch64) sha=5d0b0e3aeab240f41920c633a6eaf97599be6eedda034b36e858ede7dba5e535 ;; \
      *) exit 1 ;; esac && \
    archive="lychee-$(uname -m)-unknown-linux-musl" && \
    wget -qO tool.tgz "https://github.com/lycheeverse/lychee/releases/download/lychee-v0.24.2/$archive.tar.gz" && \
    echo "$sha  tool.tgz" > tool.sha256 && sha256sum -c tool.sha256 && \
    mkdir -p /runtime/tmp /runtime/usr/share/licenses/lychee && chmod 1777 /runtime/tmp && \
    tar -xzf tool.tgz -C /runtime --strip-components=1 "$archive/lychee"
WORKDIR /runtime/usr/share/licenses/lychee
RUN url=https://raw.githubusercontent.com/lycheeverse/lychee/2bba271688c1abb1503097a064e6c3bc1d1b6a9b && \
    wget -q "$url/LICENSE-APACHE" "$url/LICENSE-MIT" && \
    echo '992df51ac0d6b07c1d7cb310dbeb60ed72b03a6a937779b273f82bdb6a757f6f  LICENSE-APACHE' > /src/licenses.sha256 && \
    echo '7175e5dd1db3111bbab4e5bafcab2544780452bb6ca8f347b0187446498630d1  LICENSE-MIT' >> /src/licenses.sha256 && \
    sha256sum -c /src/licenses.sha256
WORKDIR /src
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /entrypoint main.go

FROM scratch AS final
COPY --from=build /runtime/ /
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /entrypoint /entrypoint
COPY lychee.toml /etc/lychee.toml
WORKDIR /github/workspace
ENTRYPOINT ["/entrypoint"]
LABEL org.opencontainers.image.title="maintenance-check-links" org.opencontainers.image.source="https://github.com/tdesaules/github-actions" org.opencontainers.image.licenses="GPL-3.0-only AND (Apache-2.0 OR MIT)"
