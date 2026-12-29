# Changelog

## Unreleased

Version 0.52.0.

### Breaking Changes

- Wire names now use the MyTraceLight name: the `mytracelight-trace` header, `mytracelight-*` baggage members, the
  `X-MyTraceLight-Auth` and `X-MyTraceLight-Rate-Limits` headers and the `application/x-mytracelight-envelope` content
  types. Trace continuation needs MyTraceLight SDKs with these names on both sides. This SDK can send the W3C
  `traceparent` header (`PropagateTraceparent`) but does not read it.
- Attributes set by the SDK are renamed to `mytracelight.*` (for example `mytracelight.release`,
  `mytracelight.environment`, `mytracelight.origin` and `mytracelight.sdk.name`).

## 0.51.1

- Public release of the MyTraceLight Go SDK.
