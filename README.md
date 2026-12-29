<p align="center">
  <a href="https://mytracelight.my.id/?utm_source=github&utm_medium=logo" target="_blank">
    <b>MyTraceLight</b>
  </a>
</p>

# Official MyTraceLight SDK for Go

[![Go Report Card](https://goreportcard.com/badge/github.com/Endless-Creative-Corp/mytracelight-go)](https://goreportcard.com/report/github.com/Endless-Creative-Corp/mytracelight-go)
[![go.dev](https://img.shields.io/badge/go.dev-pkg-007d9c.svg?style=flat)](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go)

`mytracelight-go` provides a MyTraceLight client implementation for the Go programming
language. See [MyTraceLight](https://mytracelight.my.id/) for the product.

## Requirements

The only requirement is a Go compiler.

We follow Go's [official release policy](https://go.dev/doc/devel/release#policy),
supporting the two most recent Go releases. Each major Go release is supported
until there are two newer major releases. The exact versions are defined in
[`go.mod`](go.mod).

## Installation

`mytracelight-go` can be installed like any other Go library through `go get`:

```console
$ go get github.com/Endless-Creative-Corp/mytracelight-go@latest
```

Check out the [list of released versions](https://github.com/Endless-Creative-Corp/mytracelight-go/releases).

## Configuration

To use `mytracelight-go`, you’ll need to import the `mytracelight-go` package and initialize
it with your DSN and other [options](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go#ClientOptions).

If not specified in the SDK initialization, the DSN, Release and Environment
are read from the environment variables `MYTRACELIGHT_DSN`, `MYTRACELIGHT_RELEASE` and
`MYTRACELIGHT_ENVIRONMENT`, respectively.

More on this in the [MyTraceLight Go SDK documentation](https://app.mytracelight.my.id/docs/platforms/go).

## Usage

The SDK supports reporting errors and tracking application performance.

To get started, have a look at one of our [examples](_examples/):
- [Basic error instrumentation](_examples/basic/main.go)
- [Error and tracing for HTTP servers](_examples/http/main.go)

We also provide a [complete API reference](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go).

For more detailed information about how to get the most out of `mytracelight-go`,
check out the official documentation:

- [MyTraceLight Go SDK documentation](https://app.mytracelight.my.id/docs/platforms/go)

## Resources

- [Bug Tracker](https://github.com/Endless-Creative-Corp/mytracelight-go/issues)
- [GitHub Project](https://github.com/Endless-Creative-Corp/mytracelight-go)
- [![go.dev](https://img.shields.io/badge/go.dev-pkg-007d9c.svg?style=flat)](https://pkg.go.dev/github.com/Endless-Creative-Corp/mytracelight-go)
- [Documentation](https://app.mytracelight.my.id/docs/platforms/go)

## License

Licensed under the MIT License. See LICENSE for copyright notices.
