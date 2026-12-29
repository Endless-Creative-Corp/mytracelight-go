<p align="center">
  <a href="https://mytracelight.my.id/?utm_source=github&utm_medium=logo" target="_blank">
    <b>MyTraceLight</b>
  </a>
</p>

# Official MyTraceLight SDK for Go

[![Go Report Card](https://goreportcard.com/badge/github.com/Endless-Creative-Corp/mytracelight-go)](https://goreportcard.com/report/github.com/Endless-Creative-Corp/mytracelight-go)
[![go.dev](https://img.shields.io/badge/go.dev-pkg-007d9c.svg?style=flat)](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go)

`mytracelight-go` provides a MyTraceLight client implementation for the Go programming
language. This is the next generation of the Go SDK for [MyTraceLight](https://mytracelight.my.id/),
intended to replace the `raven-go` package.

> Looking for the old `raven-go` SDK documentation? See the Legacy client section [here](https://docs.mytracelight.my.id/clients/go/).
> If you want to start using `mytracelight-go` instead, check out the [migration guide](https://docs.mytracelight.my.id/platforms/go/migration/).

## Requirements

The only requirement is a Go compiler.

We follow Go's [official release policy](https://go.dev/doc/devel/release#policy),
supporting the two most recent Go releases. Each major Go release is supported
until there are two newer major releases. The exact versions are defined in
[`GitHub workflow`](.github/workflows/test.yml).

In addition, we run tests against the current master branch of the Go toolchain,
though support for this configuration is best-effort.

## Installation

`mytracelight-go` can be installed like any other Go library through `go get`:

```console
$ go get github.com/Endless-Creative-Corp/mytracelight-go@latest
```

Check out the [list of released versions](https://github.com/Endless-Creative-Corp/mytracelight-go/releases).

## Configuration

To use `mytracelight-go`, you’ll need to import the `mytracelight-go` package and initialize
it with your DSN and other [options](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#ClientOptions).

If not specified in the SDK initialization, the
[DSN](https://docs.mytracelight.my.id/product/mytracelight-basics/dsn-explainer/),
[Release](https://docs.mytracelight.my.id/product/releases/) and
[Environment](https://docs.mytracelight.my.id/product/mytracelight-basics/environments/)
are read from the environment variables `MYTRACELIGHT_DSN`, `MYTRACELIGHT_RELEASE` and
`MYTRACELIGHT_ENVIRONMENT`, respectively.

More on this in the [Configuration section of the official MyTraceLight Go SDK documentation](https://docs.mytracelight.my.id/platforms/go/configuration/).

## Usage

The SDK supports reporting errors and tracking application performance.

To get started, have a look at one of our [examples](_examples/):
- [Basic error instrumentation](_examples/basic/main.go)
- [Error and tracing for HTTP servers](_examples/http/main.go)

We also provide a [complete API reference](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go).

For more detailed information about how to get the most out of `mytracelight-go`,
check out the official documentation:

- [MyTraceLight Go SDK documentation](https://docs.mytracelight.my.id/platforms/go/)
- Guides:
  - [net/http](https://docs.mytracelight.my.id/platforms/go/guides/http/)
  - [echo](https://docs.mytracelight.my.id/platforms/go/guides/echo/)
  - [fasthttp](https://docs.mytracelight.my.id/platforms/go/guides/fasthttp/)
  - [fiber](https://docs.mytracelight.my.id/platforms/go/guides/fiber/)
  - [gin](https://docs.mytracelight.my.id/platforms/go/guides/gin/)
  - [iris](https://docs.mytracelight.my.id/platforms/go/guides/iris/)
  - [logrus](https://docs.mytracelight.my.id/platforms/go/guides/logrus/)
  - [negroni](https://docs.mytracelight.my.id/platforms/go/guides/negroni/)
  - [slog](https://docs.mytracelight.my.id/platforms/go/guides/slog/)
  - [zerolog](https://docs.mytracelight.my.id/platforms/go/guides/zerolog/)

## Resources

- [Bug Tracker](https://github.com/Endless-Creative-Corp/mytracelight-go/issues)
- [GitHub Project](https://github.com/Endless-Creative-Corp/mytracelight-go)
- [![go.dev](https://img.shields.io/badge/go.dev-pkg-007d9c.svg?style=flat)](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go)
- [![Documentation](https://img.shields.io/badge/documentation-mytracelight.io-green.svg)](https://docs.mytracelight.my.id/platforms/go/)
- [![Discussions](https://img.shields.io/github/discussions/Endless-Creative-Corp/mytracelight-go.svg)](https://github.com/Endless-Creative-Corp/mytracelight-go/discussions)
- [![Stack Overflow](https://img.shields.io/badge/stack%20overflow-mytracelight-green.svg)](http://stackoverflow.com/questions/tagged/mytracelight)

## License

Licensed under
[The MIT License](https://opensource.org/licenses/mit/), see
[`LICENSE`](LICENSE).

## Community

involved and help us improve the SDK!
