# Regression tests

Run from the repository root with Go 1.26 or newer, a C compiler, Docker,
OpenSSL, Bash, Python 3 and curl. Install promtool to include the metrics lint
step. CI supplies it automatically.

```sh
go test -race -shuffle=on ./...
docker build -t exporter:test .
tests/smoke.sh exporter:test
```

The smoke test runs the image against a local TLS fixture with a disposable
certificate and fake token. It does not require a Railway account. Docker runs
`/exporter healthcheck` against the local HTTP listener. This checks liveness
only. The scrape assertions check that actual service metrics are available.

Treat changes to the golden Prometheus output as API changes. The promtool
baseline preserves four legacy unit abbreviations for dashboard compatibility.
