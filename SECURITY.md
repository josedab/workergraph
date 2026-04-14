# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 1.x     | ✅ Yes             |
| < 1.0   | ❌ No              |

## Reporting a Vulnerability

**Please do not open public issues for security vulnerabilities.**

If you discover a security vulnerability in WorkerGraph, please report it responsibly using one of these methods:

1. **GitHub Security Advisories (preferred):** Navigate to the [Security Advisories](https://github.com/workergraph/workergraph/security/advisories/new) page and submit a private report.
2. **Email:** Send details to **security@workergraph.dev**.

### What to include

- A description of the vulnerability and its potential impact.
- Steps to reproduce or a proof-of-concept.
- The affected version(s) and component(s).

### What to expect

- **Acknowledgement** within **2 business days**.
- An initial assessment and plan within **5 business days**.
- A fix or mitigation released as soon as practical, typically within **30 days** for confirmed vulnerabilities.
- Credit in the release notes (unless you prefer to remain anonymous).

## Scope

The following are considered security issues:

- Remote code execution
- Authentication or authorization bypass
- Data exposure or leakage
- Injection vulnerabilities (SQL, command, GraphQL)
- Denial of service via resource exhaustion
- Dependency vulnerabilities with a known exploit

The following are **not** security issues (please open a regular issue instead):

- Feature requests or general bugs
- Performance issues without a security impact
- Issues requiring physical access to the host
