# Contributing to Redivisor

Thanks for your interest in Redivisor! This document is a short pointer until
the `M1` release ships a full developer handbook.

## Code of conduct

This project follows the
[Contributor Covenant v2.1](./CODE_OF_CONDUCT.md). By participating, you agree
to uphold it.

## License & sign-off (DCO)

- Code is licensed under the **Apache License 2.0**.
- Contributions are accepted under the **Developer Certificate of Origin**
  ([DCO][dco]). Sign each commit with `git commit -s` so it adds a
  `Signed-off-by: Your Name <you@example.com>` trailer.
- We do **not** require a CLA.

[dco]: https://developercertificate.org/

## Before you start

- Check the [open issues][issues] and the
  [Discussions tab][discussions] to avoid duplicate work.
- For larger changes (new external interfaces, security-impacting,
  data-model changes), please open an issue first so we can align on the
  approach — an RFC document under `docs/rfcs/` will be required for M4+.
- New contributors: look for `good-first-issue` and `help-wanted` labels.

[issues]: https://github.com/lee101570/redivisor/issues
[discussions]: https://github.com/lee101570/redivisor/discussions

## Development workflow

> The toolchain below is what M1 targets. Some commands are placeholders
> until the corresponding code lands.

Prerequisites:

- Go **1.23+** (1.24+ recommended)
- Node **22+** (24+ recommended) for the web UI
- Docker (for integration tests against Redis containers)
- `make`

Typical loop:

```sh
make tidy        # go mod tidy
make build       # compile the redivisor binary
make test        # unit tests
make lint        # go + frontend lint
```

Run the server locally (once M1 wiring is in place):

```sh
make dev         # hot-reload backend + frontend dev server
```

## Pull requests

- Branch from `main`, keep PRs focused (one logical change per PR).
- Add or update tests for behaviour changes.
- Add or update locale keys for any user-facing string (see
  [`work/08-i18n.md`](work/08-i18n.md) once it is published).
- Make sure CI is green; the maintainer will not start a deep review
  before that.
- Squash-merge is the default. Keep the PR title in the imperative mood
  (e.g. `feat(backup): wire BGSAVE retrieval`).

## Commit conventions

[Conventional Commits][conv] are **encouraged but not enforced**:

```
feat(backup): wire BGSAVE retrieval for standalone
fix(ui):     hide credentials in error toasts
docs:        clarify retention policy preview behaviour
```

[conv]: https://www.conventionalcommits.org/en/v1.0.0/

Internationalised PR titles are fine; English is preferred for visibility.

## Reporting bugs / requesting features

Use the GitHub issue templates (`bug_report`, `feature_request`).
For security issues, **do not** open a public issue — follow
[`SECURITY.md`](./SECURITY.md) instead.

## Maintainer responsiveness

- New issues: triaged within 24–72 hours.
- New PRs: first review response targeted within 7 days.

If something is urgent or feels stuck, ping the issue with a polite nudge.
