# RabbitMQ check contracts

This is the v1 wire contract for distributed checks. The current worker still claims and submits over HTTP. [#12](https://github.com/AmirehsanK/pulse/issues/12) will connect the services and declare the topology. [#13](https://github.com/AmirehsanK/pulse/issues/13) will exercise broker failures.

## Messages

| Routing key | JSON Schema | Example | Publisher | Queue owner and consumer |
| --- | --- | --- | --- | --- |
| `check.request.v1` | [Request](v1/request.schema.json) | [Due check](v1/request.example.json) | API scheduler | Worker pool |
| `check.result.v1` | [Result](v1/result.schema.json) | [HTTP 503](v1/result.example.json) | Worker | API |

Use UTF-8 JSON, AMQP content type `application/json`, persistent delivery and a mandatory publish to the durable direct exchange `pulse.checks`. Each owner declares one durable quorum queue named `pulse.<routing key>` and binds it to the corresponding key. All worker replicas compete on the same request queue. The notifier continues to use the PostgreSQL notification outbox.

Validate against the schema selected by the routing key with Draft 2020-12 format assertions enabled. Resolve the shared [envelope](v1/envelope.schema.json) locally. The body type and integer `schema_version` must agree with the route. Reject unknown fields. A change that invalidates existing producers or consumers needs a new schema directory, version and routing key. Deploy consumers before switching publishers, then drain the old queues.

- **Identity.** Use a fresh UUID `event_id` for each new message and copy it to AMQP `message_id`. Preserve the body and event ID across retries. A result gets its own event ID and copies the request ID into `request_event_id` and AMQP `correlation_id`.
- **Schedule.** Copy `monitor_id`, positive signed 64-bit `job_id`, `scheduled_at` and `lease_token` from the lease into both messages. Preserve integer precision. A reclaimed job keeps its ID and scheduled time but gets a fresh token, expiry and request event ID. The examples use fictitious identifiers.
- **Time.** Use RFC 3339 UTC timestamps ending in `Z`. The publisher sets `emitted_at` once. The worker reports `finished_at` for diagnostics. PostgreSQL assigns the authoritative check time when committing the result. Arrival order and worker clocks never advance a failure streak.
- **Domain checks.** The worker must validate the URL against its trusted origins, require a timeout shorter than the interval and respect `lease_expires_at`. The API checks the job's monitor, schedule and token against storage, validates the observation against the expected HTTP status, and owns all state transitions. Schema validation alone cannot establish these facts. An HTTP failure, transport error or probe timeout is a valid result. A missing message is never an observation.

## Delivery and recovery

Delivery is at least once. Use manual acknowledgments. A successful handoff requires a positive publisher confirm **and no mandatory return**. A broker can confirm an unroutable publication. See [RabbitMQ publisher confirms](https://www.rabbitmq.com/docs/confirms).

1. The API scheduler retains pending publication in durable storage until handoff. Retry an uncertain publish with the original event ID. Keep a single authoritative schedule in PostgreSQL.
2. The worker acknowledges a request only after handing off its result. Retry publishing the same observation without repeating a completed probe. A crash before acknowledgment can still cause a second HTTP request. Discard expired requests without probing and let the scheduler reclaim the lease.
3. The API acknowledges a result after the transaction commits or an identical replay is verified. Deduplicate by job and lease plus the stored observation, even if the event ID differs. Acknowledge obsolete leases without changing state. Quarantine conflicting results for the same lease. A stale delivery must never reschedule a monitor or open another incident.

### Retry and dead-letter policy

- For transient processing errors allow **three attempts** per message. The original has AMQP header `pulse-retry=0` (absent means zero). On the first two failures publish the same body with the counter incremented to the owner's delay queue, then acknowledge the original only after handoff. Never retry past request expiry.
- Bind `pulse.<key>.retry.1` and `pulse.<key>.retry.2` to the direct exchange `pulse.retry` using `<key>.1` and `<key>.2`. Apply queue TTLs of 1 and 2 seconds respectively. Dead-letter expired retries back to `pulse.checks` using the original routing key. Here `<key>` includes the version.
- Reject malformed, incompatible or conflicting messages and exhausted retries without requeue. Route them via the work queue's dead-letter exchange `pulse.dead` to `pulse.<key>.dead` using the original key. The queue owner inspects these messages. Never automatically replay the dead queue.
- If handoff fails, leave the original unacknowledged and back off before reconnecting. Use a quorum queue [delivery limit](https://www.rabbitmq.com/docs/quorum-queues#poison-message-handling) of three redeliveries as a separate crash backstop. Configure at-least-once dead-lettering with reject-publish overflow for work and delay queues. Restrict access to retry and dead queues like the originals. Log event and job IDs only, never tokens, target URLs or message bodies.

Run `go test -v ./contracts/checks/v1` without a broker to validate the examples and incompatible payloads.
