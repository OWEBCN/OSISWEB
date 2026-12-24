# OWEB Documentation

This directory contains specifications, architecture, security requirements, implementation notes, quality evidence, and operational guidance.

## Categories
| Directory | Contents |
|---|---|
| 00-project/ | Project overview and management |
| 01-requirements/ | Product and functional requirements |
| 02-analysis-design/ | User flows and interface design |
| 03-architecture/ | System and technical architecture |
| 04-database/ | Database design, ERD, and migration guide |
| 05-api/ | API specifications and OpenAPI |
| 06-security/ | Security, authentication, and authorization |
| 07-implementation/ | Module implementation documents |
| 08-quality-assurance/ | QA, testing, and acceptance |
| 09-deployment/ | Deployment planning and release gates |
| 10-operations/ | Operations and maintenance |
| 11-training/ | User onboarding and training |
| 12-decisions/ | Architecture Decision Records |
| 13-runbooks/ | Operational procedures |
| archive/ | Superseded documents retained for traceability |

## Active delivery references
- ../progress.md — authoritative rolling status of verified implementation, PRs, CI, decisions, blockers, and next work.
- PROJECT_PROGRESS.md — chronological implementation history and supporting evidence; not a separate live status authority.
- 07-implementation/parallel-delivery-wave-plan.md — dependency-aware parallel delivery and merge discipline.
- 07-implementation/m2.5-existing-source-read-inventory.md — existing Operations read routes, permission codes, scope resolvers, and safe M2.5 projection boundaries.
- 07-implementation/oweb-600-work-item-backlog.md — 600 uniquely tracked audit and verification work items across 11 lanes. Unverified entries are not assumed defects.

## Document rules
- Give each document a stable identifier, title, version, and status where applicable.
- Distinguish approved decisions from proposals, assumptions, and open questions.
- Update affected documents when behavior, API contracts, database structure, or permissions change.
- Never store credentials, recovery codes, MFA secrets, or production personal data here.
- Keep public repository content limited to material approved for public visibility.
- Mark superseded guidance clearly and link to its replacement; retain historical records when needed for auditability.
