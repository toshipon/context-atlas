# Kumo order platform (synthetic)

Kumo is a made-up order platform for small shops. Shop staff take orders in a web app, a worker
settles them, and a nightly job on AWS aggregates them into reports. Nothing here describes a real
system, account or person.

架空の小売店向け受注プラットフォームです。実在のシステム・アカウント・人物とは関係ありません。

## Repository

- `infra/azure`: the order service on Azure, in `dev`, `stg` and `prod`.
- `infra/aws`: the reporting pipeline on AWS, in `stg` and `prod`.
- `docs/spec`: the specification, in Japanese.
- `docs/adr`: decision records.
