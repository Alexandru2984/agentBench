# Security policy

## Reporting

Report suspected vulnerabilities privately through **Security → Report a vulnerability** on GitHub. If that button is missing, open an issue that asks for a private contact and contains no details. Do not open reports containing production telemetry, credentials, personal data or exploit traffic against the live service.

## Scope

AgentBench source, its dedicated service/database configuration, collector authentication, privacy filtering, import parsers and deployment assets. Unrelated VPS applications, provider systems and other users' agents are out of scope and must not be tested.

## Expectations

Security reports should include affected revision, reproduction using synthetic data, impact and suggested remediation. Do not include real secrets or raw sessions. Defensive fixes are prioritized for cross-user access, credential exposure, privacy filtering, unsafe imports, command/path execution and production isolation.

No claim of zero vulnerabilities or universal provider/legal compliance is made. Dependency findings are evaluated for applicability before upgrades.
