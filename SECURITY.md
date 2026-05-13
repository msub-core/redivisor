# Security Policy

## Supported versions

Redivisor is **pre-alpha** (M1 in progress). Until `v1.0`, only the latest
tagged release (and `main`) receives security fixes. After `v1.0` we plan to
support the current minor release line plus the previous minor for 6 months.

| Version | Status |
| --- | --- |
| `0.x` (pre-alpha) | Latest tag only |
| `>= 1.0` | Current minor + previous minor for 6 months (planned) |

## Reporting a vulnerability

Please **do not** open a public GitHub issue for security problems. Instead:

1. Use GitHub's [private vulnerability reporting][gh-private] on this
   repository.
2. As an alternative, email `security@redivisor.dev` (domain is provisional
   until the project picks a permanent address — until then, contact a
   maintainer privately via GitHub).
3. Include:
   - A description of the issue and its impact.
   - Steps to reproduce, or a proof-of-concept.
   - Affected versions or commits, if known.
   - Any suggested remediation.

[gh-private]: https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability

We aim to acknowledge new reports within **3 business days** and to ship a fix
within **7 days** of confirmation, depending on severity.

## Disclosure timeline

- Day 0: report received.
- Within 3 business days: acknowledgement + initial triage.
- Within 7 days of confirmation: patched release (severity permitting).
- 14 days after patch: public advisory (CVE if applicable). The reporter may
  request a shorter or longer window; we will accommodate when reasonable.

## Scope

In scope:

- Authentication and authorization bypass in the Redivisor server, CLI, or TUI.
- Tampering with backup artifacts, audit log integrity, or stored credentials.
- Remote code execution, SSRF, SQL injection, command injection in Redivisor.
- Cross-site scripting and CSRF in the dashboard.

Out of scope (typically):

- Vulnerabilities in upstream Redis itself — report those to the
  [Redis project][redis-security].
- Issues that require the attacker to already have administrative access
  to the Redivisor host.
- Social engineering, physical attacks, denial-of-service via resource
  exhaustion on misconfigured deployments.

[redis-security]: https://redis.io/docs/latest/operate/oss_and_stack/security/

## Hardening guidance

Until the dedicated operator handbook lands, the short list:

- Always set `REDIVISOR_MASTER_KEY` (or `REDIVISOR_MASTER_KEY_FILE`) to a
  high-entropy value and store it outside the host's persistent disk.
- Terminate TLS in front of Redivisor (or enable the built-in TLS option
  once available) — never expose plain HTTP on untrusted networks.
- Restrict the storage adapter credentials to the minimum required actions
  (`PutObject`/`GetObject`/`HeadObject`/`DeleteObject` for S3, etc.).
- Keep audit-log export and review part of your operations rotation.

## Credit

Reporters who follow this policy are credited in the release notes and the
advisory unless they request to remain anonymous.
