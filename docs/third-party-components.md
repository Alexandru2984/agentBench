# Third-party components

No third-party source code has been copied into AgentBench adapters. Integrations are implemented against official interfaces and synthetic fixtures. Significant runtime/build dependencies:

| Component | Role | License |
|---|---|---|
| Go standard library | Backend/collector | BSD-3-Clause |
| Gin | HTTP routing/middleware | MIT |
| pgx v5 | PostgreSQL driver/pool | MIT |
| golang.org/x/crypto | Argon2id | BSD-3-Clause |
| rsc.io/qr | QR codes for authenticator setup | BSD-3-Clause |
| React / React DOM | UI | MIT |
| React Router | Client routing | MIT |
| TypeScript | Strict frontend types | Apache-2.0 |
| Vite / plugin-react | Frontend build | MIT |
| Tailwind CSS / PostCSS / Autoprefixer | Styling/build | MIT |
| TanStack Query | Server state | MIT |
| Apache ECharts | Accessible analytics charts | Apache-2.0 |
| Lucide | Icons | ISC |
| Geist | Interface typeface, served by the application | OFL-1.1 |
| Vitest / Testing Library / jsdom | Frontend tests | MIT |
| Playwright | Browser tests | Apache-2.0 |

Transitive Go dependencies are pinned in `go.sum`; frontend dependencies are pinned in `web/package-lock.json`. Review `go list -m all` and `npm ls` for the complete resolved inventory. CI runs govulncheck and npm production audit. Copyright/license notices remain with dependencies; none are removed.

OpenCode, Claude Code, Codex CLI and Gemini CLI are external products and are not bundled. Official documentation references do not grant rights to hosted services. ccusage parsers/code have not been copied. No application license has been selected by the implementation.
