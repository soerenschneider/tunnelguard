# tunnelguard

[![Go Report Card](https://goreportcard.com/badge/github.com/soerenschneider/tunnelguard)](https://goreportcard.com/report/github.com/soerenschneider/tunnelguard)
![ci-workflow](https://github.com/soerenschneider/tunnelguard/actions/workflows/ci.yml/badge.svg)
![release-workflow](https://github.com/soerenschneider/tunnelguard/actions/workflows/release-please.yml/badge.svg)

**tunnelguard** is a lightweight tool that monitors WireGuard peers for their last handshake and resets the peer if no handshake has been sent within a defined time period. This is especially useful in scenarios where the device on the other end of the WireGuard connection has a dynamic IP address, such as devices using dial-up connections or mobile networks with frequently changing IP addresses.

---

## Features

- **Automatic Peer Reset**: Tunnelguard monitors the handshake times of WireGuard peers and resets the peer if no handshake has occurred within the specified timeout. This helps ensure a clean connection when the remote peer's IP address changes.
- **No Dependencies**: Tunnelguard uses only the Go standard library, making it simple to compile and deploy without worrying about external dependencies.
- **Easy Configuration**: Can be easily configured using a JSON-based configuration file.
- **Metrics Export**: Exports metrics in the Prometheus format for monitoring purposes.

## How It Works

Tunnelguard checks the peers of the WireGuard interface every 30 seconds to 3 minutes, depending on how close the oldest handshake is to the timeout:

- A peer whose last handshake is older than **3 minutes** (or that never completed one) is considered stale.
- A stale peer is reset by re-applying its `Endpoint` from the WireGuard config (`wg set <iface> peer <key> endpoint <endpoint>`), which makes WireGuard resolve the hostname again.
- Only peers whose endpoint is a hostname (e.g. `vpn.example.com:51820`) are reset. Peers with a literal IP endpoint or no endpoint are monitored, but never reset, as re-applying them can't change anything.
- If a peer stays stale, further resets back off exponentially: 30s, 1m, 2m, 4m, then every 8m. The backoff is cleared as soon as the peer completes a handshake again.
- If reading the peers or the WireGuard config, or resetting a peer fails, tunnelguard checks the interface and tries to bring it up with `wg-quick up <iface>` if it is down.

## Requirements

- `wg` and `wg-quick` (wireguard-tools) must be available in `$PATH`; tunnelguard exits at startup otherwise.
- Tunnelguard needs permission to manage the WireGuard interface, i.e. it must run as root or with the `CAP_NET_ADMIN` capability.

## Installation

To install **tunnelguard**, you can either download the precompiled binaries or compile it from source.

### Precompiled Binaries

You can download the precompiled binary for your platform from the releases section of this repository.

#### Verifying a release
Every release ships `checksum.sha256`, signed keyless with [cosign](https://github.com/sigstore/cosign) by the
release workflow:

```shell
cosign verify-blob checksum.sha256 \
  --bundle checksum.sha256.sigstore.json \
  --certificate-identity "https://github.com/soerenschneider/tunnelguard/.github/workflows/release-please.yml@refs/heads/main" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com"
sha256sum -c checksum.sha256 --ignore-missing
```

Release container images are signed the same way and have an SBOM and build provenance attached:

```shell
cosign verify ghcr.io/soerenschneider/tunnelguard:<version> \
  --certificate-identity "https://github.com/soerenschneider/tunnelguard/.github/workflows/release-please.yml@refs/heads/main" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com"
```

The builds are reproducible: checking out the release tag and running `make release` yields the same checksums.

### Building from Source

To build **tunnelguard** from source, you will need [Go](https://golang.org/doc/install) installed. Once Go is installed, follow these steps:

```bash
git clone https://github.com/soerenschneider/tunnelguard.git
cd tunnelguard
make build
```

This will generate a `tunnelguard` binary that you can run directly.

## Configuration

Tunnelguard uses a simple JSON configuration file that defines the WireGuard interface, the configuration file for the WireGuard setup, and the metrics file. All options are optional; missing options use their default value. Unknown options are rejected at startup to catch typos.

## Configuration Options

| Option            | Type   | Default Value                           | Description                                                                         |
|-------------------|--------|-----------------------------------------|-------------------------------------------------------------------------------------|
| wg_interface_name | string | wg0                                     | The name of the WireGuard interface to monitor.                                     |
| wg_config_file    | string | /etc/wireguard/wg0.conf                 | Path to the WireGuard configuration file.                                           |
| peer_names        | dict   |                                         | A mapping of WireGuard public keys to human-readable names for logging and metrics. |
| metrics_file      | string | /var/lib/node_exporter/tunnelguard.prom | File path where Prometheus-compatible metrics are written.                          |

Metrics are written for the [node_exporter textfile collector](https://github.com/prometheus/node_exporter#textfile-collector). Set `metrics_file` to `""` to disable writing metrics. If the directory of the default path doesn't exist, metrics are disabled with a warning; if the directory of a configured path doesn't exist, tunnelguard exits at startup.

> **Upgrading from v1.1.0 or earlier:** the option `pubkey_dict` was renamed to `peer_names`.

### Example JSON config
```json
{
    "wg_interface_name": "wg0",
    "wg_config_file": "/etc/wireguard/wg0.conf",
    "peer_names": {
      "HUB2HTmOU08ceEe2fQMpzXsBEJoxK+UjV+60rTFZfk8=": "Home Router",
      "4HSO4ReY0T4W6pm9/45KaYSllbHboE+W1s+jnvEZZXw=": "Mobile Device"
    },
    "metrics_file": "/var/lib/node_exporter/tunnelguard.prom"
}
```

## Usage

If the defaults work for you, you will not need to supply a configuration and can just start running it.

```bash
# ./tunnelguard --help
Usage of ./tunnelguard:
  -config string
        Path of config file
  -debug
        Print debug logs
  -version
        Print version and exit

```

## Exported Metrics

Tunnelguard exports Prometheus-compatible metrics for monitoring WireGuard peers. Below is a list of available metrics:

| Metric Name                                            | Type    | Description                                                                                                                                          |
|--------------------------------------------------------|---------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| `tunnelguard_heartbeat_timestamp_seconds`              | gauge   | The timestamp of the last Tunnelguard invocation.                                                                                                    |
| `tunnelguard_errors_total`                             | counter | Number of errors encountered by Tunnelguard.                                                                                                         |
| `tunnelguard_peers_resets_total`                       | counter | Number of times a WireGuard peer has been reset due to missing handshakes. Includes labels for the peer's public key and its nice name (if defined). |
| `tunnelguard_peers_latest_handshake_timestamp_seconds` | gauge   | The timestamp of a peer's most recent handshake, `0` if it never completed one. Includes labels for the peer's public key, its nice name (if defined) and whether it is `resettable`. |
| `tunnelguard_version`                                  | gauge   | Always `1`; labels contain the version of tunnelguard and Go.                                                                                         |

Metrics of peers that are removed from the interface are dropped. Additionally, the standard Go runtime and process metrics (`go_*`, `process_*`) are exported with the label `app="tunnelguard"`.
