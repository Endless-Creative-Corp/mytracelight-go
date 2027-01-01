# Changelog

## 1.1.1

- `rasp`: decoys: paths and API keys no legitimate client uses, from your MyTraceLight settings. Using one is reported as a critical detection.
- `rasp`: payloads inside SQL comments and in deeply nested JSON are inspected; they passed unseen before.
- `rasp`: an allowlisted input no longer hides a second one from the sink checks.

## 1.0.0

First MyTraceLight release.

- Traces travel in the `mytracelight-trace` header and in `mytracelight-*` baggage members.
- Requests authenticate with `X-MyTraceLight-Auth`; `X-MyTraceLight-Rate-Limits` tells the SDK when to slow down.
- Attributes set by the SDK start with `mytracelight.`, for example `mytracelight.op` and `mytracelight.release`.
- To continue a trace, both services need a MyTraceLight SDK. This SDK can also send the W3C `traceparent` header
  (`PropagateTraceparent`) but does not read it.
