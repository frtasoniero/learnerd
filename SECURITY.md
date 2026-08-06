# Security Policy

## Reporting A Vulnerability

Please do not report security vulnerabilities in public issues. Use [GitHub private vulnerability reporting](https://github.com/frtasoniero/learnerd/security/advisories/new) and include:

- A clear description of the issue and its potential impact.
- Steps to reproduce it or a minimal proof of concept.
- Any affected versions, operating systems, or terminal environments.
- Suggested mitigations, when available.

The maintainer will assess the report privately and coordinate disclosure through the advisory.

## Supported Versions

Until the first tagged release, the current `main` branch is supported. After releases begin, security fixes target the latest released version.

## Scope Notes

Learnerd is a local, single-process application. Its JSON store does not coordinate concurrent processes, and it does not provide network services or authentication. Unexpected filesystem access, data exposure, data corruption, or dependency vulnerabilities are all appropriate to report privately.