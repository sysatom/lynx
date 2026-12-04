# Docker exporter payload includes image, exit fields, and attributes

## Why

The Docker exporter payload only carried `Action`, `Name`, `ID`, and
`Type`. Operators and pipelines could not see the image, exit code, or
Compose/label attributes that Docker already puts on the event, so the
event detail view looked empty and filters had nothing useful to match.

## Decision

Keep top-level `Action` and `Name` so catalog title templates
(`Container {{.Action}}: {{.Name}}`) keep working. Promote `Image`
(from Actor attributes, else `From`), and when present `ExitCode`,
`ExecDuration`, and `Signal`. Pass through `From` and `Scope` when set.
Retain the full Actor `Attributes` map under `Attributes` for labels
and Compose keys. Do not invent fields Docker did not send.

## Gave up

- Storing the raw Engine event JSON verbatim as the payload. A small
  promoted surface is easier for pipelines than nested
  `Actor.Attributes.*` only, while still keeping the full map.
- Filtering Desktop/vendor attribute noise. Arbitrary allowlists would
  drop Compose labels operators actually want.

## How we know

- `TestDockerPayload_PromotesImageExitAndKeepsAttributes_Behavior` and
  `TestDockerPayload_FallsBackImageFromFrom_Behavior` cover the shape.
- `go test ./cmd/exporter/docker/` and `go tool task lint` pass.
