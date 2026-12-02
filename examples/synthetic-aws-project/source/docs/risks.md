# Risks

Known risks of the orders service, reviewed at each release.

| Risk                                       | Impact                                                      | Affects                  | Mitigation                                         |
| ------------------------------------------ | ----------------------------------------------------------- | ------------------------ | -------------------------------------------------- |
| Accidental deletion of the orders database | Orders are lost until a backup is restored to a new instance | `aws_db_instance.orders` | Automated backups kept as ADR 0003 decides          |
