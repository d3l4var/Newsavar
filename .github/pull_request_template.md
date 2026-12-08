## What and why

<!-- The change, and the failure mode or gap it closes. -->

## Verification

<!-- Commands you ran and what they printed. "Tests pass" is not enough. -->

- [ ] `gofmt -l ./cmd ./internal ./tests` prints nothing
- [ ] `go vet ./...` clean
- [ ] `go test -race -count=1 -p 1 ./...` green with `NEWS_PLATFORM_TEST_DATABASE_URL` set
- [ ] New behaviour has a test that fails without the change
- [ ] No migration was edited in place (a new one was added instead)
- [ ] No secret, token or DSN with a password is in the diff
