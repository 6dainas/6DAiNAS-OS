# Message bus in Rust (pilot)

The same service as `services/message-bus`, written in Rust: same API, config file, card database, unix
socket, service token and gateway registration. Nothing installs it yet; the Go service is still the one in use.
It reads the API description and the sample config from `services/message-bus`.

    cargo test
    cargo zigbuild --release --target x86_64-unknown-linux-musl   # or aarch64-…-musl, armv7-…-musleabihf

`MESSAGE_BUS_VERSION` at build time sets what `-v` prints.

## Differences from the Go service

- Error texts for malformed requests are worded differently. Status codes are the same.
- Answers are not compressed (they are small and stay on the machine).
- Paths outside `/v2` and `/doc` get 404 rather than an empty 200.
- Polling socket.io clients always get the text form of the protocol. The binary form garbled non-ASCII text.
  JSONP polling is not supported.
- Socket.io session ids are random, not 1, 2, 3.
- Event websockets notice at once when a client leaves, not at the next message or ping.
- A stop doesn't wait for idle polling clients.
- Registered types are kept in memory only. The Go service's database of them is deleted at every start anyway.
- Log lines don't name the source file and function.
