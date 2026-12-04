# Stats "Events over time" empty series

## Why

After the range switch started padding the chart from Since/Until in
UTC, Timeline looked up rollup counts with those UTC hours as
time.Time map keys. Postgres/Ent often returns the same instant in
Local or a fixed zone. Go includes Location in map equality, so every
bar became 0. Totals and breakdowns still used the rows directly, so
the KPIs looked fine. Peak walked the all-zero series and stayed the
zero time (year 1 after localizing).

A second problem: 30-day hourly padding is about 720 columns, each
with min-width 3px and a 2px gap, so the card overflowed and only the
first days (11-04, 11-10) were visible even after counts were fixed.

## Decision

Normalize every rollup hour to UTC before using it as a map key.
Peak is the busiest hourly rollup, never a zero time: the card shows
an em dash instead of formatting year 1. The 30-day chart uses daily
bars so the whole window fits; 24h and 7d stay hourly, with a denser
column style when there are more than 96 bars.

## Gave up

Keeping 30-day hourly bars and relying only on CSS shrink. A 720-bar
sparkline would be hard to hover and did not match how the chart is
read. The store and details table remain hourly.
