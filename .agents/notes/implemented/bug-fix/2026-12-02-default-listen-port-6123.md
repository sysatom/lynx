# Default listen port matches config template (6123)

## Why

With no config file, `config.Default()` listened on `0.0.0.0:8080`, while
`docs/reference/config.yaml`, the local `lynx.yaml`, and the BDD docs already
used `6123`. README and the docker exporter still pointed operators at
`127.0.0.1:8080`, so a default start and the documented URL disagreed.

## Decision

The server default listen address is `0.0.0.0:6123`. README, exporter usage
examples, and the docker exporter's default `LYNX_URL` use `127.0.0.1:6123`.
Connector endpoints that happen to use port 8080 (Miniflux, Shiori, and
others) are left unchanged; those are upstream services, not Lynx.

## Gave up

Leaving 8080 as a historical default and documenting a override. The template
and existing local config had already settled on 6123.

## How we know

`TestLoad_MissingFileReturnsDefaults_Behavior` asserts `Default().Listen` is
`0.0.0.0:6123`. A repo-wide search for 8080 after the change only finds
connector and test fixtures for other services.
