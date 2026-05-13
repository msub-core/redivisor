# Redivisor

> Self-hosted Redis dashboard with first-class backup, restore, and multi-topology operations.

Redivisor is an open-source web dashboard for managing Redis instances. It treats
**backup automation**, **reliable restore**, and **consistent operations across
Standalone / Sentinel / Cluster topologies** as first-class concerns — the gap
left by existing key-browser-centric tooling.

> Status: **pre-alpha (M1 in progress)**. APIs, CLI flags, and on-disk formats
> may change without notice until `v1.0`. See the roadmap for the current
> milestone targets.

[한국어 README](#한국어)

## Highlights (target for v1.0)

- **Backup-first UX** — one-click and scheduled RDB snapshots; selective
  `DUMP`/`RESTORE` backups; rotation policies; integrity verification.
- **Topology-aware** — Standalone, Sentinel, and Cluster with a unified UX.
- **Multiple storage targets** — local volumes, S3-compatible (MinIO, R2, AWS),
  SFTP, and WebDAV.
- **Self-hosted, single binary** — Go binary, multi-arch Docker image, Helm
  chart, and Homebrew tap.
- **i18n from day one** — Korean, English, and Simplified Chinese.
- **Built for operators** — REST + WebSocket API, CLI parity with the dashboard,
  audit log, Prometheus metrics, RBAC (viewer / operator / admin).

## Status & milestones

| Milestone | Version | Focus |
| --- | --- | --- |
| M1 — Foundation | v0.1.x | Standalone backup + restore guide + key browser |
| M2 — Automation & Storage | v0.3.x | Schedules, retention, S3/SFTP/WebDAV, notifications |
| M3 — HA Topologies | v0.5.x | Sentinel and Cluster, `DUMP`/`RESTORE`, dry-run restore |
| M4 — Multi-tenancy & Polish | v1.0.0 | RBAC, Postgres metastore, Helm, TUI, full i18n |

## Quick start

> Quick start commands are placeholders while M1 is in progress. They will be
> finalized for the first public release.

```sh
# Coming soon — multi-arch Docker image
docker run -d \
  -p 8080:8080 \
  -e REDIVISOR_MASTER_KEY=$(openssl rand -base64 32) \
  -v redivisor-data:/var/lib/redivisor \
  ghcr.io/lee101570/redivisor:edge
```

## License

Licensed under the **Apache License 2.0**. See [`LICENSE`](./LICENSE).

## Security

Please report vulnerabilities privately — see [`SECURITY.md`](./SECURITY.md).

## Contributing

Issues, ideas, and pull requests are welcome. See
[`CONTRIBUTING.md`](./CONTRIBUTING.md) and the
[Contributor Covenant Code of Conduct](./CODE_OF_CONDUCT.md).

---

## 한국어

**Redivisor** — 백업·복원·운영을 한 곳에서 다루는 셀프호스팅 Redis 관리 대시보드.

Redivisor는 Redis 인스턴스 운영에서 가장 자주 마주치는 세 가지 작업 —
**(1) 안전한 백업 자동화**, **(2) 신뢰할 수 있는 복원**,
**(3) Standalone / Sentinel / Cluster 토폴로지의 일관된 운영** — 을
OSS 생태계에서 1급 시민으로 다루는 도구입니다.

> 상태: **pre-alpha (M1 진행 중)**. `v1.0` 이전까지 API·CLI 옵션·파일 형식은
> 사전 공지 없이 변경될 수 있습니다.

### 주요 기능 (v1.0 목표)

- **백업·복원 중심 UX** — 즉시 및 스케줄 RDB 백업, `DUMP`/`RESTORE` 선택 백업,
  보존 정책(rotation), 무결성 검증
- **토폴로지 인식** — Standalone, Sentinel, Cluster를 동일한 UX로
- **다양한 스토리지** — 로컬 볼륨, S3 호환(MinIO, R2, AWS), SFTP, WebDAV
- **셀프호스팅 단일 바이너리** — Go 바이너리, 멀티아치 Docker, Helm Chart,
  Homebrew Tap
- **첫날부터 다국어** — 한국어 / 영어 / 중국어 간체
- **운영자 친화** — REST + WebSocket API, 대시보드와 동등한 CLI, 감사 로그,
  Prometheus 메트릭, RBAC(viewer / operator / admin)

### 라이선스

[Apache License 2.0](./LICENSE).

### 보안 신고

취약점은 비공개로 [`SECURITY.md`](./SECURITY.md) 절차에 따라 신고해주세요.

### 기여

[`CONTRIBUTING.md`](./CONTRIBUTING.md), [`CODE_OF_CONDUCT.md`](./CODE_OF_CONDUCT.md).
