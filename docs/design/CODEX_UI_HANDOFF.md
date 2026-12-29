# Prompt — UI implementation handoff

Read AGENTS.md, ROADMAP.md and all supplied files in docs/design/ first.

The approved xóm Agent V1 UI reference is docs/design/prototype/index.html, the 25 HTML layout files next to it, shared assets/styles.css, assets/app.js and the four PNG reference boards in docs/design/references/. Read DESIGN_SPEC.md.

1. Preserve the approved dark navy + indigo + teal design and main hierarchy. Do not redesign it.
2. Extract reusable React/TypeScript/Vite components. Use shadcn/ui and Tailwind where useful, preserving tokens, dimensions, spacing and states. Implement light/system modes and desktop/iPad/mobile.
3. Implement the routes and functional controls listed in DESIGN_SPEC. The HTML prototype is a visual and interaction reference, *not* production code or a substitute for backend.
4. Connect real Go REST/SSE/SQLite state. Replace every mocked runtime metric and prototype login with actual data. If unknown, show Unknown/Unavailable, never simulate a successful operation.
5. Preserve account isolation, explicit approvals, workspace-only permissions and NAS resource defaults. Never expose Codex CLI or credentials, use root or allow automatic production deploy.
6. Run browser screenshots/e2e tests at 1440x960, 834x1112, 390x844, compare with supplied reference images. Fix clipping and verify form, navigation and states.
7. First validate Codex CLI on DSM Docker; in parallel build app shell if safe. Update PROGRESS.md after each phase. Do not mark Phase 00 validated without actual NAS test.

Start implementation now; do not merely produce a new plan or another mockup.
