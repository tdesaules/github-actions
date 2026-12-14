FROM docker.io/library/alpine:3.23@sha256:f3d55900449227ae9e237ede521e7b665d53a253b42065ba90b9db9275e198ad AS build
RUN apk add --no-cache go=1.25.10-r0
WORKDIR /src
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /entrypoint main.go

FROM docker.io/library/alpine:3.23@sha256:f3d55900449227ae9e237ede521e7b665d53a253b42065ba90b9db9275e198ad AS python-deps
RUN apk add --no-cache python3=3.12.16-r0 py3-pip=25.1.1-r2 py3-yaml=6.0.3-r0
USER 65532:65532
RUN python3 -m pip install --no-cache-dir --no-deps --target /tmp/deps markdown-it-py==4.0.0 mdurl==0.1.2
COPY validate.py /tmp/check/
COPY test_validate.py /tmp/check/
RUN PYTHONPATH=/tmp/deps python3 -B -m unittest discover -s /tmp/check

FROM docker.io/library/alpine:3.23@sha256:f3d55900449227ae9e237ede521e7b665d53a253b42065ba90b9db9275e198ad AS final
RUN apk add --no-cache python3=3.12.16-r0 py3-yaml=6.0.3-r0
COPY --from=python-deps /tmp/deps/ /opt/
ENV PYTHONPATH=/opt PYTHONDONTWRITEBYTECODE=1
COPY validate.py /opt/validate.py
COPY --from=build /entrypoint /entrypoint
WORKDIR /github/workspace
ENTRYPOINT ["/entrypoint"]
LABEL org.opencontainers.image.title="skills-validate" org.opencontainers.image.source="https://github.com/tdesaules/github-actions" org.opencontainers.image.licenses="GPL-3.0-only"
