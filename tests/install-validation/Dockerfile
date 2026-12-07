# Install-validation harness for v0.6.0.
#
# Runs the real installer/install.sh -p against an assembled build/ tree
# inside a clean Debian container, with systemctl + docker + useradd
# mocked. Lets us assert what the post-install file layout looks like
# without disturbing any real machine.

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        bash coreutils findutils util-linux \
        tar gzip sed grep \
        python3 \
        curl \
        openssl \
        sudo \
        procps \
        ncurses-bin \
        net-tools \
    && rm -rf /var/lib/apt/lists/*

# install.sh's Check_Memory uses `free`; Show() uses `tput` for terminal width
ENV TERM=xterm-256color

# Mocks
COPY tests/migration/lib/mock-systemctl.sh           /usr/local/bin/systemctl
COPY tests/migration/lib/mock-docker.sh              /usr/local/bin/docker
COPY tests/install-validation/lib/mock-curl.sh       /usr/local/bin/curl
COPY tests/install-validation/lib/mock-security-provisioner.sh /test/lib/mock-security-provisioner.sh
COPY tests/install-validation/lib/mock-ai-provisioner.sh /test/lib/mock-ai-provisioner.sh
COPY tests/install-validation/lib/mock-ai-host-resource.sh /usr/local/libexec/mock-ai-host-resource
RUN chmod +x /usr/local/bin/systemctl /usr/local/bin/docker /usr/local/bin/curl
RUN chmod +x /test/lib/mock-security-provisioner.sh /test/lib/mock-ai-provisioner.sh
RUN chmod +x /usr/local/libexec/mock-ai-host-resource \
    && ln -s /usr/local/libexec/mock-ai-host-resource /usr/local/bin/free \
    && ln -s /usr/local/libexec/mock-ai-host-resource /usr/local/bin/df
# useradd / netstat / smartctl / udevil / parted / mount.cifs / smbd —
# install.sh's Install_Depends + Configuration_Addons probe for these.
# We provide trivial stubs so the dependency checks pass.
# update.sh additionally probes for wget, samba, mount.mergerfs, unzip and
# apparmor_status.
RUN for bin in useradd usermod systemctl-user devmon@devmon \
               smartctl parted netstat udevil smbd mount.cifs ntfs-3g \
               wget samba mount.mergerfs unzip apparmor_status ; do \
        echo '#!/bin/sh' > "/usr/local/bin/$(basename $bin)" ; \
        echo 'exit 0'    >> "/usr/local/bin/$(basename $bin)" ; \
        chmod +x         "/usr/local/bin/$(basename $bin)" ; \
    done
RUN printf '#!/bin/sh\nprintf "rclone v1.61.1\\n"\n' > /usr/local/bin/rclone \
    && chmod +x /usr/local/bin/rclone

# Test assertion lib
COPY tests/migration/lib/assert.sh /test/lib/assert.sh
COPY tests/install-validation/lib/security-release-assertions.sh /test/lib/security-release-assertions.sh
COPY tests/install-validation/lib/ai-release-assertions.sh /test/lib/ai-release-assertions.sh
COPY tests/install-validation/lib/test-signing.sh /test/lib/test-signing.sh

# Install scripts under test (live)
COPY installer/install.sh /test/installer/install.sh
COPY installer/update.sh  /test/installer/update.sh
RUN chmod +x /test/installer/install.sh /test/installer/update.sh

# Scenarios
COPY tests/install-validation/scenarios/ /test/scenarios/
RUN chmod -R +x /test/scenarios/

# The v0.6.0 release build (assembled outside, mounted via -v at run time;
# included here as fallback so the image is self-contained for CI).
# At run time: docker run -v /tmp/6dainas-build-v0.6.0/build:/build ...
WORKDIR /test
CMD ["bash", "-c", "echo 'Run: bash /test/scenarios/04-fresh-install.sh (or 05-upgrade.sh)'"]
