# Operator runbook

## Local admin bootstrap

Use an isolated development database. Register one operator-controlled account through the API, then use a database operator account to verify the user row and promote only its verified ID. Record the change in your operator change log. Production admin provisioning requires a separately reviewed process and verified identity.

```sql
SELECT id, email, role FROM users WHERE email = 'operator@example.test';
-- Bind the verified row ID with your SQL client's parameter mechanism.
UPDATE users SET role = 'admin' WHERE id = ? AND role = 'customer';
```

Login normally. Privileged requests use the current role from MySQL. To revoke a compromised user, remove their rows from `sessions` using the verified user ID and follow the operator identity-recovery process.

## Database and migration incidents

Use separate deployment and API database principals. Grant DDL and Goose locking privileges to the migration principal. The API uses scoped access to catalog, identity, session and audit tables. Configure verified MySQL TLS for off-host connections. Keep migrations out of API startup and apply them before serving the new application.

The migration lock serializes deploys. MySQL DDL implicitly commits, so a failure in a multi-statement migration can leave partial changes. Inspect the Goose history and actual DDL against the versioned migration before repairing or restoring. Rehearse backups and restore in an isolated environment. On DB outage, remove the instance from traffic via readiness, investigate MySQL and its connection budget, then rerun health checks. Retain request IDs for correlation.

## Launch checks

- Configure HTTPS at the ingress, sanitize forwarded headers there, and set exact frontend origins and ingress CIDRs. Keep secure cookies enabled.
- Establish a retention policy and schedule bounded deletion of expired rows in `sessions` and `guest_sessions`. Establish an account recovery and verified operator provisioning process.
- Review request limits under realistic traffic. M1 throttles per process and resets its counters after restart. Configure shared ingress controls when running multiple instances.
- Review and test least privilege, monitoring, backup restore, privacy obligations, and applicable payment and tax policies. Schedule independent security review before launch.
- Payment sandbox integration, recovery drills, and all real-payment activation require later milestone work and explicit launch approval.
