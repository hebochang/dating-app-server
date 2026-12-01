# 99相亲服务端

This repository contains a go-zero platform scaffold. Domain methods intentionally
return `codes.Unimplemented` until their business requirements are implemented.

- Keep generated protobuf files reproducible from `proto/` and use `make generate`.
- Preserve authentication and service authorization on placeholder routes.
- Store credentials in environment variables or Kubernetes Secrets. Log IDs and
  operational metadata, never tokens, identity documents, chat bodies or answers.
- Business state belongs in the owning database. Redis state must be recoverable.
- Write durable events in the same transaction as domain changes. Consumers must
  implement idempotency and observable retry behavior before being enabled.
- Run `make check`, `make test`, and the relevant configuration validation after edits.
- Production manifests describe capacity and topology. Actual throughput needs a
  workload-specific load test before making availability or QPS claims.
