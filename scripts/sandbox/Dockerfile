# A throwaway Linux box for trying flamconf by hand: a fresh build of this
# checkout, a sample registry and an empty home folder, so install, adopt,
# save, update, uninstall and restore never touch your real dotfiles.
# Built and started by scripts/sandbox.sh; see "Trying flamconf in a sandbox"
# in the README.

FROM golang:1.24-bookworm AS build
# The image only runs its own Go release (GOTOOLCHAIN=local); let it fetch
# the newer one go.mod asks for, so a bump of go.mod never breaks the sandbox.
ENV GOTOOLCHAIN=auto
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags "-X main.version=sandbox" -o /out/flamconf ./cmd/flamconf \
 && /out/flamconf completion bash > /out/flamconf.bash \
 && /out/flamconf completion zsh > /out/_flamconf

FROM ubuntu:24.04
# The programs the example modules are for, an editor for `flamconf edit`,
# and sudo so suggested commands such as `sudo apt install ...` can be tried.
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      bash-completion ca-certificates git less locales neovim sudo tree zsh \
 && rm -rf /var/lib/apt/lists/* \
 && locale-gen en_US.UTF-8
ENV LANG=en_US.UTF-8 EDITOR=nvim

RUN useradd --create-home --shell /bin/bash tester \
 && echo 'tester ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/tester

COPY --from=build /out/flamconf /usr/local/bin/flamconf
COPY --from=build /out/flamconf.bash /usr/share/bash-completion/completions/flamconf
COPY --from=build /out/_flamconf /usr/share/zsh/vendor-completions/_flamconf
COPY examples/registry /opt/flamconf/example-registry
COPY scripts/sandbox/entrypoint.sh /usr/local/bin/sandbox-entrypoint

USER tester
WORKDIR /home/tester
ENTRYPOINT ["sandbox-entrypoint"]
CMD ["bash", "-l"]
