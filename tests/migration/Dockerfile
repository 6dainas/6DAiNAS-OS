# Test harness for installer/6dainas-migrate-paths*.sh
# A Debian sandbox that simulates a v0.5.x install — populated /etc/casaos,
# /var/lib/casaos/{db,apps,AppData,www,appstore}, /var/run/casaos,
# /var/log/casaos, /usr/share/casaos — so the migration script can be exercised
# end-to-end without touching a real production install.
#
# systemctl and docker are MOCKED. The migration runs with --skip-containers,
# meaning Stage 7 (recreate app containers) is no-op'd. Container-recreate
# logic must be validated on the production install separately. See
# docs/Refactor-Planning.md § 7.4.

FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        bash coreutils findutils util-linux \
        tar gzip sed grep \
        python3 \
        sudo \
    && rm -rf /var/lib/apt/lists/*

# Mock binaries take precedence over real ones in /usr/local/bin
COPY tests/migration/lib/mock-systemctl.sh /usr/local/bin/systemctl
COPY tests/migration/lib/mock-docker.sh    /usr/local/bin/docker
RUN chmod +x /usr/local/bin/systemctl /usr/local/bin/docker

# Migration scripts under test
COPY installer/6dainas-migrate-paths.sh          /usr/bin/6dainas-migrate-paths
COPY installer/6dainas-migrate-paths-rollback.sh /usr/bin/6dainas-migrate-paths-rollback
RUN chmod +x /usr/bin/6dainas-migrate-paths /usr/bin/6dainas-migrate-paths-rollback

# Test helpers
COPY tests/migration/seed-legacy-state.sh /test/seed-legacy-state.sh
COPY tests/migration/lib/assert.sh        /test/lib/assert.sh
COPY tests/migration/scenarios/           /test/scenarios/
RUN chmod -R +x /test/seed-legacy-state.sh /test/scenarios/

WORKDIR /test

# Default: print help; tests run via `docker run ... bash scenarios/NN-*.sh`
CMD ["bash", "-c", "echo 'Run a scenario: bash /test/scenarios/01-forward.sh'"]
