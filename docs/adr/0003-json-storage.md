---
id: adr-0003
date: 2026-11-27
rules:
  - id: index-size
    quote: files over 64 MiB
    subject: MaxIndexBytes
    attribute: value
    op: '<='
    value: 64
    unit: MiB
---

# ADR 0003: JSON storage as a single canonical file

- Status: accepted. ADR 0028 writes each record on a line of its own instead of indenting it,
  and raises the size limit to 256 MiB.
- Date: 2026-11-27

## Context

The spec asks for lightweight JSON records, no mandatory database, incremental updates, and tests
that compare incremental results with full rebuilds.

## Decision

- The whole knowledge index is one file, `atlas-index.json`, in a directory the caller chooses
  (by convention `.atlas/`, which is git-ignored).
- Serialization is canonical: collections are sorted by record ID, object keys are sorted, the
  indent is two spaces and the file ends with a newline. Two indexes with the same records produce
  the same bytes. This is what makes "incremental equals full rebuild" a byte comparison in phase 5.
- The index holds no wall-clock "generated at" field, for the same reason.
- Writes validate the index, write a temporary file in the same directory and rename it over the
  target. A single file makes the rename atomic for the whole index; a multi-file layout would
  need a manifest to detect a half-written set.
- Reads refuse symbolic links and files over 64 MiB, parse the JSON and validate it with the schema.
  A load never returns an unvalidated index.
- There is no storage interface. `storage-json` exports `loadIndex` and `saveIndex`.

## Consequences

- Every save rewrites the file. Acceptable for metadata-only indexes; a few thousand records are a
  few megabytes.
- Revisit when an index approaches the size limit, when partial loading is needed, or when a second
  backend appears. Per-collection files or SQLite are the candidates, and that is the moment to
  introduce a storage port.
- The index file can contain summaries derived from private sources. It must not be committed for
  real projects. Only synthetic fixtures are committed.
