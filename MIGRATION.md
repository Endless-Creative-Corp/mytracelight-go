# Migration Guide

## 0.51 to 0.52

The names that the SDK sends and reads changed. The Go API did not change.

| Old prefix or name | New name |
| --- | --- |
| trace header | `mytracelight-trace` |
| baggage members | `mytracelight-<key>` |
| authentication header | `X-MyTraceLight-Auth` |
| rate limit response header | `X-MyTraceLight-Rate-Limits` |
| log, metric and span attributes set by the SDK | `mytracelight.<name>` |

- Upgrade all services that share a trace together. Trace continuation needs a MyTraceLight SDK with the new names
  on both sides. This SDK can send the W3C `traceparent` header (`PropagateTraceparent`) but does not read it.
- Allow the headers `mytracelight-trace` and `baggage` in the CORS configuration of services that browsers call.
- Update dashboards, alerts and `BeforeSendLog` / `BeforeSendMetric` callbacks that read the old attribute names.
