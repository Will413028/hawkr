# Hawkr

An e-commerce platform for buyers, sellers, and platform operators: a Go backend and two Next.js web apps sharing one Protobuf API contract. The mobile app is being rewritten in Swift ([ADR](docs/adr/2026-12-06-ios-only-swift-single-app.md)); the former Flutter apps are at tag `flutter-freeze-2026-12-06`.

## Architecture

```
website (Next.js, buyers+sellers) ─┬─ Connect (api/) ─▶ backend (Go modular monolith) ─▶ PostgreSQL
admin (Next.js, operators) ───────┘
```

- **API contract:** `api/` holds the Protobuf + [Connect](https://connectrpc.com) definitions. Clients call it through generated code (`packages/hawkr-api-ts`); endpoints still served by the REST gateway are described in `backend/api/openapi/openapi.yaml`.
- **Backend:** a Go modular monolith with enforced dependency directions (`backend/internal/modules/`). Services not yet moved into it run behind a REST gateway in `backend/services/` and `backend/gateway/`.
- **Shared packages:** UI text catalog, icons, Taiwan address codes, and native sign-in live in `packages/`, generated from a single source where possible.

## Repository layout

| Path | What it is |
|---|---|
| [`backend/`](backend/) | Go modular monolith |
| [`website/`](website/) | Next.js site for buyers and sellers |
| [`admin/`](admin/) | Next.js operator console |
| [`ios/`](ios/) | SwiftUI iOS app |
| [`api/`](api/) | Protobuf + Connect contract |
| [`packages/`](packages/) | Shared TypeScript packages |
| [`docs/`](docs/) | Architecture decision records and cross-project conventions |
| [`mutation/`](mutation/) | Mutation-testing manifests run in CI |

## Getting started

Tool versions are pinned in the repository: Go in `backend/.go-version`, Node in `.nvmrc`, pnpm in `package.json` (`packageManager`), buf in `api/.buf-version`.

```bash
pnpm install        # website and admin share one pnpm workspace
```

Each project's README has its own setup and run commands:
[backend](backend/README.md) · [website](website/README.md) · [admin](admin/README.md)

## Development

- **Checks:** CI lives in [`.github/workflows/`](.github/workflows/); run the same checks locally before pushing. Each project's README lists them.
- **Changing the API:** edit `api/`, then regenerate every client in the same change (`make connect` in `backend/`, `pnpm --filter @hawkr/api gen:api` and `make -C ios generate`).
- **Conventions:** [`AGENTS.md`](AGENTS.md) holds the cross-project rules; decisions are recorded in [`docs/adr/`](docs/adr/).
- **Branches:** work lands on `dev` through pull requests; `main` only receives `dev` via merge commits.

## Security

Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). Third-party assets keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
