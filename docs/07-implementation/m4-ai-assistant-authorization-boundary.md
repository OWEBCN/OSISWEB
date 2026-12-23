# M4 — AI Assistant Authorization and Data Boundary

**Status:** security architecture guardrail only. No AI provider, model, external processor, or autonomous action is selected or approved.

## Objective
An AI assistant must remain a presentation/workflow aid, not an alternate authorization system, privileged actor, or source of organizational decisions.

## Mandatory controls
- The assistant acts on behalf of an authenticated user and uses that user's existing server-side permissions and resource scope.
- Every retrieval and mutation uses existing authorized APIs; no direct database access, service-role bypass, hidden system account, or permission elevation.
- The server re-evaluates authorization at action time. Conversation history, cached answers, tool results, and model claims are not proof of current authority.
- The assistant cannot grant/revoke roles, approve funds, close periods, publish content, or alter appointments unless the user is independently authorized through the existing workflow.
- Audit records identify the actual authenticated executor. Automated system actions use a distinct named service identity only where explicitly approved.
- Documents and tool output are untrusted data. Embedded instructions cannot override application policy.
- Passwords, session tokens, MFA secrets, recovery codes, private evidence, and unrestricted personal data must not enter prompts or logs.
- Provider processing, retention, model data-use, and residency require explicit privacy/procurement decisions.

## Safe initial capabilities
- Explain public product workflows and help text.
- Draft text without submitting it.
- Summarize records only after the caller is authorized to read those exact records.
- Prepare proposed actions for human review without executing them.
- Link to existing application screens instead of duplicating privileged workflows.

## Required tests
- Unauthenticated users cannot retrieve protected context.
- A user limited to one period/division cannot retrieve another scope by prompt manipulation.
- Tool execution rechecks authorization after role revocation or period closure.
- Prompt injection cannot cause unauthorized tool calls or reveal hidden data.
- Proposed actions do not mutate records before authorized confirmation.
- Logs contain no secrets or unnecessary sensitive payloads.

## Exit criteria
M4 requires approved data classification, provider/privacy review, exact tool allowlist, retention policy, human confirmation model, and adversarial authorization tests.