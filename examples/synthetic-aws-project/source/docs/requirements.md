# Requirements

## REQ-001 Backup retention

Automated database backups must be retained for at least 14 days, so that data can be restored
after an error that goes unnoticed for up to two weeks. This requirement comes from the internal
disaster recovery policy (wiki page `policies/disaster-recovery`).

## REQ-002 Availability

The orders database must survive the loss of one availability zone without manual intervention.
