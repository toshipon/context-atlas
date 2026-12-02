# Orders service (synthetic)

Orders is a fictional service used as a test fixture. Nothing here describes a real system.

## Objectives

- Accept and store customer orders.
- Keep order data recoverable after operator error or the loss of an availability zone.

## Architecture

- `orders-api`: a container service that handles HTTP requests.
- `orders-db`: a PostgreSQL database that stores orders.

The API depends on the database. Infrastructure is defined in `infra/`.
