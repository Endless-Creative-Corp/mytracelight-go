# Contributing to mytracelight-go

Hey, thank you if you're reading this, we welcome your contribution!

## Sending a Pull Request

Please help us save time when reviewing your PR by following this simple
process:

1. Is your PR a simple typo fix? Read no further, **click that green "Create
   pull request" button**!

2. For more complex PRs that involve behavior changes or new APIs, please
   consider [opening an **issue**][new-issue] describing the problem you're
   trying to solve if there's not one already.

   A PR is often one specific solution to a problem and sometimes talking about
   the problem unfolds new possible solutions. Remember we will be responsible
   for maintaining the changes later.

3. Fixing a bug and changing a behavior? Please add automated tests to prevent
   future regression.

4. Practice writing good commit messages. We have [commit
   guidelines][commit-guide].

5. Guidelines for PR submitters:

   - Good PR descriptions are very helpful and most of the time they include
     **why** something is done and why done in this particular way. Also list
     other possible solutions that were considered and discarded.
   - Be your own first reviewer. Make sure your code compiles and passes the
     existing tests.

[new-issue]: https://github.com/Endless-Creative-Corp/mytracelight-go/issues/new/choose
[commit-guide]: https://www.conventionalcommits.org/

See also the [SDK documentation](https://app.mytracelight.my.id/docs/platforms/go).

## Testing

```console
$ go test
```

### Watch mode

Use: https://github.com/cespare/reflex

```console
$ reflex -g '*.go' -d "none" -- sh -c 'printf "\n"; go test'
```

### With data race detection

```console
$ go test -race
```

### Coverage

```console
$ go test -race -coverprofile=coverage.txt -covermode=atomic && go tool cover -html coverage.txt
```

## Linting

Lint with [`golangci-lint`](https://github.com/golangci/golangci-lint):

```console
$ golangci-lint run
```

## Release

1. Update `CHANGELOG.md` with new version in `vX.X.X` format title and list of changes.

   The command below can be used to get a list of changes since the last tag, with the format used in `CHANGELOG.md`:

   ```console
   $ git log --no-merges --format=%s $(git describe --abbrev=0).. | sed 's/^/- /'
   ```

2. Set `SDKVersion` in `mytracelight.go` and the `mytracelight-go` requirement in every submodule `go.mod` to the new version.

3. Tag the commit: `<dir>/vX.X.X` for every submodule first, then `vX.X.X` for the root module, pushed on its own.
   The `Release` workflow checks the tags and creates the GitHub release.
