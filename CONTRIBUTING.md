# Contributing to OWEB

This repository uses a milestone-based development process.

## Before changing code

1. Identify the active milestone and its acceptance criteria.
2. Read the relevant requirements, business rules, architecture, and security documents.
3. Keep changes focused on one task.
4. Update documentation when behavior, API contracts, database structure, or permissions change.

## Branches and commits

Use a short-lived branch for each change, for example:

- `feature/<short-description>`
- `fix/<short-description>`
- `docs/<short-description>`
- `chore/<short-description>`

Do not force-push shared branches or commit secrets.

Recommended commit prefixes:

- `feat:` new functionality
- `fix:` bug fix
- `docs:` documentation
- `test:` tests
- `refactor:` code restructuring
- `chore:` maintenance

## Quality checks

Before a change is considered complete:

- Run the relevant formatter and linter.
- Run relevant unit and integration tests.
- Add or update tests for changed behavior.
- Check authorization on the backend for protected operations.
- Review the diff for secrets and accidental data exposure.
- Update related documentation.

## Security

Do not open a public issue containing credentials, personal data, or details of an exploitable vulnerability. Report sensitive security concerns privately to the repository maintainer.
