# Kura (synthetic)

Kura is a fictional stock-keeping service used as a test fixture. Nothing here describes a real
system.

The command in `cmd/kura` serves the HTTP API of `internal/api`, which keeps stock in a store
from `internal/store`. Amounts of money are in `pkg/money`. `tools/gen` is a module of its own
that writes code from templates.
