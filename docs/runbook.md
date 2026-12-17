# Operator runbook

## Local admin bootstrap

Use an isolated development database. Register one operator-controlled account through the API, then use a database operator account to verify the user row and promote only its verified ID. Record the change in your operator change log. Production admin provisioning requires a separately reviewed process and verified identity.

```sql
SELECT id, email, role FROM users WHERE email = 'operator@example.test';
-- Bind the verified row ID with your SQL client's parameter mechanism.
UPDATE users SET role = 'admin' WHERE id = ? AND role = 'customer';
```

Login normally. Privileged requests use the current role from MySQL. To revoke a compromised user, remove their rows from `sessions` using the verified user ID and follow the operator identity-recovery process.

## Postman admin requests

Use the local **CafeFlow M1** collection. Set `base_url` to `http://localhost:8080/api/v1` and `origin` to the exact value in `FRONTEND_ORIGINS`, typically `http://localhost:5173`. Keep the credentials in local Postman variables.

1. Run **Login** with your provisioned admin account. Keep Postman's cookie jar enabled and use the same hostname for login and admin requests.
2. Run **Profile** and confirm the response has `"role": "admin"`.
3. Run **GET products** or **GET categories** to find existing records. Set `product_id` or `category_id` manually when working with an existing record.
4. Creating a category or product automatically saves its returned ID. **POST products** uses the saved `category_id` in its JSON body. The detail, update, and delete URLs use the saved IDs. Check the ID before updating or deleting. Edit the example request bodies with the values you want to save. Invalid values return a `fields` map.

The collection adds `Origin` and `X-CSRF-Protection: 1` before sending write requests to `base_url`. Open a saved request in the collection or save a new request under **CafeFlow M1** to use that script. Standalone requests need those headers entered in the Headers tab. Set `Content-Type: application/json` for JSON bodies. A `csrf_forbidden` response identifies the failed header check in `detail`. A `401 unauthorized` points to credentials or the session cookie. A `403 forbidden` on an admin route points to the account role.

## Database and migration incidents

Use separate deployment and API database principals. Grant DDL and Goose locking privileges to the migration principal. The API uses scoped access to catalog, identity, session and audit tables. Configure verified MySQL TLS for off-host connections. Keep migrations out of API startup and apply them before serving the new application.

The migration lock serializes deploys. MySQL DDL implicitly commits, so a failure in a multi-statement migration can leave partial changes. Inspect the Goose history and actual DDL against the versioned migration before repairing or restoring. Rehearse backups and restore in an isolated environment. On DB outage, remove the instance from traffic via readiness, investigate MySQL and its connection budget, then rerun health checks. Retain request IDs for correlation.

## Launch checks

- Configure HTTPS at the ingress, sanitize forwarded headers there, and set exact frontend origins and ingress CIDRs. Keep secure cookies enabled.
- Establish a retention policy and schedule bounded deletion of expired rows in `sessions` and `guest_sessions`. Establish an account recovery and verified operator provisioning process.
- Review request limits under realistic traffic. M1 throttles per process and resets its counters after restart. Configure shared ingress controls when running multiple instances.
- Review and test least privilege, monitoring, backup restore, privacy obligations, and applicable payment and tax policies. Schedule independent security review before launch.
- Payment sandbox integration, recovery drills, and all real-payment activation require later milestone work and explicit launch approval.
