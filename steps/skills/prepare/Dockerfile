FROM docker.io/library/alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS build
RUN apk add --no-cache go=1.25.10-r0
WORKDIR /src
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /entrypoint main.go
RUN case "$(uname -m)" in \
      x86_64) sha=fa21e2fc70046fcfd0e43e5e4613873ab799aff3d9dc8559c00d31b270e417d0 ;; \
      aarch64) sha=4be21b21ec9699af4d330b224aeba8a41d41d8f5b351ca2da8a9ea2bdc36380f ;; \
      *) exit 1 ;; esac && \
    wget -qO cliff.tar.gz "https://github.com/orhun/git-cliff/releases/download/v2.14.2/git-cliff-2.14.2-$(uname -m)-unknown-linux-musl.tar.gz" && \
    echo "$sha  cliff.tar.gz" > cliff.sha256 && sha256sum -c cliff.sha256 && tar -xzf cliff.tar.gz --strip-components=1 git-cliff-2.14.2/git-cliff

FROM docker.io/library/alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2 AS final
RUN apk add --no-cache git=2.52.1-r0 \
    && git config --system --add safe.directory /github/workspace
COPY --from=build /src/git-cliff /usr/local/bin/git-cliff
COPY --from=build /entrypoint /entrypoint
WORKDIR /github/workspace
ENTRYPOINT ["/entrypoint"]
LABEL org.opencontainers.image.title="skills-prepare" org.opencontainers.image.source="https://github.com/tdesaules/github-actions" org.opencontainers.image.licenses="GPL-3.0-only"
