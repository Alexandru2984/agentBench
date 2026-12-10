# Performance measurements

## Environment and methodology

Measured on the production VPS on 2026-12-10: 10 CPU cores, 60 GiB RAM, PostgreSQL 18.7, Go 1.26.11, Node.js 24.16.0, shared production load (approximately 2.8 before deployment). AgentBench was built with `-trimpath -ldflags='-s -w'`.

The ingestion test used a separate `agentbench_perf` database and loopback server. Ten sequential batches of 100 synthetic canonical events (1,000 total) were posted through the real authenticated ingestion route and persisted by the two bounded workers. Batch and overview latency percentiles use nearest-rank ordering: 10 batch samples and 20 overview samples. This is a small correctness/performance smoke benchmark, not a maximum-capacity or production load test. The test database was dropped afterward.

Idle CPU was measured from `/proc/PID/stat` over five seconds without intentional API traffic. RSS came from `/proc/PID/status`. A five-second sample is a point-in-time idle check, not a long-term average.

## Results

| Measurement | Result |
|---|---:|
| Accepted synthetic events | 1,000 |
| Total ingestion time | 1.064 s |
| Sequential ingestion throughput | 940.2 events/s |
| Batch median latency | 104.4 ms |
| Batch p95 latency | 112.4 ms |
| Overview median latency | 3.97 ms |
| Overview p95 latency | 6.34 ms |
| Database growth after migrations + 1,000 events | 2,700,464 bytes (2.58 MiB) |
| Final test database size | 10,483,391 bytes (10.00 MiB) |
| Production backend RSS | 26.8 MiB |
| Production collector RSS | 16.8 MiB |
| Backend CPU over idle five-second window | 0.000% (below measurement precision) |
| Collector CPU over idle five-second window | 0.000% (below measurement precision) |
| Backend stripped binary | 25.3 MiB |
| Collector stripped binary | 6.4 MiB |

The production AgentBench database was approximately 9,742 KiB at measurement time, containing real OpenCode data and 1,226 resource samples. The smoke-test source had been deleted; the two remaining usage events were real OpenCode session snapshots.

## Frontend payload

Production Vite output after modularizing ECharts:

- Main application JavaScript: approximately 360 KiB (108 KiB gzip).
- ECharts chunk: approximately 576 KiB (196 KiB gzip), reduced from 1,126 KiB before modularization.
- React/router chunk: approximately 51 KiB (18 KiB gzip).
- Main CSS: approximately 37 KiB (8 KiB gzip).

Charts receive server-aggregated points rather than the full event history. Static hashed assets are immutable; HTML and private API responses are not publicly cached.

## Resource controls

- Backend: 512 MiB `MemoryMax`, 100% `CPUQuota`, 128 tasks, 32 configured pool connections and a 16-connection database role.
- Collector: 128 MiB `MemoryMax`, 25% `CPUQuota`, 64 tasks, two idle HTTP connections, 2,000-event spool.
- Ingestion: 256 queued batches, two workers, 100 events per batch and explicit 429 backpressure.
- Retention: 5,000-row batches with at most 20 batches per category per run.
- Sampling: 60 seconds for OpenCode and 30 seconds for resources by default; minimum 15 seconds.

## Known bottlenecks and limitations

- The 1,000-event test was sequential and does not establish behavior under hundreds of concurrent collectors.
- Official OpenCode CLI invocation dominates collector work when it runs; the five-second idle window intentionally excluded that periodic activity.
- Percentiles have small sample sizes and should not be interpreted as capacity guarantees.
- PostgreSQL storage depends heavily on session/model/project cardinality and OTLP event volume. Retention remains necessary.
- ECharts is the largest frontend chunk. Further route-level lazy loading is possible but was not required to meet the initial payload/resource targets.
