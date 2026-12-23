# UI Accessibility Regression Gates

**Status:** QA baseline; this document does not claim an accessibility audit has passed.

## Required coverage
- Every interactive control has an accessible name and correct semantic role.
- Forms expose labels, required state, validation errors, and field-level help to assistive technology.
- Keyboard-only users can reach and operate every action in logical focus order.
- Dialogs and popovers manage focus, Escape behavior, and return focus to the invoking control.
- Loading, success, empty, and error states are announced without relying on color alone.
- Focus indicators remain visible; text and controls meet reviewed contrast requirements.
- Tables have meaningful headers and responsive alternatives where needed.
- Touch targets and layouts remain usable on narrow mobile viewports.
- Reduced-motion preferences are respected.

## Test strategy
1. Add component tests for accessible names, labels, validation, and keyboard interactions.
2. Add Playwright keyboard flows for login, role management, Proker, Secretariat, and Finance screens.
3. Run automated accessibility checks as a supplement, not a substitute for manual keyboard and screen-reader review.
4. Record route, viewport, browser, assistive technology, findings, and remediation.

## Release gate
No critical workflow is considered accessible solely because an automated scanner reports zero violations. Keyboard and semantic review evidence must be attached to the relevant feature PR.