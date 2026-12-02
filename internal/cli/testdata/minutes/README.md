# The minutes fixture

A made-up project of an invented team (ADR 0078): an older decision record and the Terraform it
decided (`source/`), and the minutes of two invented meetings kept as documents of a drive
(`drive/`, served by `internal/fakeapi`). Every name in it is invented. The newer meeting decides
another backup retention than the decision record did; `cli_minutes_test.go` holds the records
and the conflicts `atlas sync` makes of it.
