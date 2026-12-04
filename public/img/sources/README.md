# Source icons

Monochrome 24×24 SVGs used by the panel next to a Source name. They are
resolved at read time from `Event.Source` (`IconForSource` /
`IconAssetPath`) and served at `/static/img/sources/<key>.svg`. They are
not stored on RawEvent or Event rows.

The Web UI paints them with the theme ink color through a CSS mask, so
`fill="currentColor"` (or an opaque shape) is enough; there is no
separate light/dark asset. Event lists and other source labels stay
monochrome. On the Apps catalog only, a low-saturation brand field
(`--source-brand` from `SourceIconTileStyle`) tints the tile and glyph.
Near-black Simple Icons colors use theme ink instead so they stay
visible in dark mode.

## Provenance

| File               | Source                     | Mark                     | Origin                                                   |
| ------------------ | -------------------------- | ------------------------ | -------------------------------------------------------- |
| `docker.svg`       | `docker`                   | Docker                   | [Simple Icons](https://simpleicons.org) 16.39.0, CC0-1.0 |
| `drone.svg`        | `drone`                    | Drone                    | Simple Icons 16.39.0, CC0-1.0                            |
| `duplicati.svg`    | `duplicati`                | Duplicati                | Simple Icons 16.39.0, CC0-1.0                            |
| `fireflyiii.svg`   | `fireflyiii`               | Firefly III              | Simple Icons 16.39.0, CC0-1.0                            |
| `gitea.svg`        | `gitea`                    | Gitea                    | Simple Icons 16.39.0, CC0-1.0                            |
| `github.svg`       | `github`                   | GitHub                   | Simple Icons 16.39.0, CC0-1.0                            |
| `grafana.svg`      | `grafana`                  | Grafana                  | Simple Icons 16.39.0, CC0-1.0                            |
| `karakeep.svg`     | `karakeep`                 | Karakeep                 | Simple Icons 16.39.0, CC0-1.0                            |
| `n8n.svg`          | `n8n`                      | n8n                      | Simple Icons 16.39.0, CC0-1.0                            |
| `prometheus.svg`   | `prometheus`               | Prometheus               | Simple Icons 16.39.0, CC0-1.0                            |
| `slack.svg`        | `slack`                    | Slack                    | Simple Icons 16.39.0, CC0-1.0                            |
| `transmission.svg` | `transmission`             | Transmission             | Simple Icons 16.39.0, CC0-1.0                            |
| `trello.svg`       | `trello`                   | Trello                   | Simple Icons 16.39.0, CC0-1.0                            |
| `trilium.svg`      | `trilium`                  | Trilium                  | Simple Icons 16.39.0, CC0-1.0                            |
| `uptimekuma.svg`   | `uptimekuma`               | Uptime Kuma              | Simple Icons 16.39.0, CC0-1.0                            |
| `event.svg`        | empty / unknown (fallback) | Three-bar activity pulse | Custom for Lynx                                          |
| `nut.svg`          | `nut`                      | Battery                  | Custom for Lynx                                          |
| `smart.svg`        | `smart`                    | Disk platter             | Custom for Lynx                                          |
| `systemd.svg`      | `systemd`                  | Service unit             | Custom for Lynx                                          |
| `demo.svg`         | `demo`                     | Play triangle            | Custom for Lynx                                          |
| `flowbot.svg`      | `flowbot`                  | Hub with three nodes     | Custom monochrome of the Flowbot mark, no gradient tile  |
| `kanboard.svg`     | `kanboard`                 | Two-column board         | Custom for Lynx                                          |
| `komga.svg`        | `komga`                    | Open book                | Custom for Lynx                                          |
| `memos.svg`        | `memos`                    | Sticky note              | Custom for Lynx                                          |
| `metube.svg`       | `metube`                   | Download arrow           | Custom for Lynx                                          |
| `miniflux.svg`     | `miniflux`                 | RSS fan                  | Custom for Lynx (not the official Miniflux wordmark)     |
| `navidrome.svg`    | `navidrome`                | Music note               | Custom for Lynx                                          |
| `netalertx.svg`    | `netalertx`                | Network signal           | Custom for Lynx                                          |
| `nocodb.svg`       | `nocodb`                   | Spreadsheet grid         | Custom for Lynx                                          |
| `shiori.svg`       | `shiori`                   | Bookmark ribbon          | Custom for Lynx                                          |
| `wakapi.svg`       | `wakapi`                   | Heartbeat line           | Custom for Lynx                                          |

Simple Icons were missing a reusable mark for Kanboard, Komga, Memos,
MeTube, Miniflux, Navidrome, NetAlertX, NocoDB, Shiori, and Wakapi, so
those (plus `demo`, `event`, and `flowbot`) are original restrained
silhouettes drawn to stay clear at 16px. They identify the service in
the panel; they are not official brand logos.

The custom Flowbot mark follows the official hub-and-nodes composition
used in Flowbot's favicon, redrawn as a single-color graphic without
the rounded gradient tile.
