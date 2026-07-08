1. Establish the Buffer-inspired UI foundation.
   Add the neutral visual token set, shell guidance, and module labels needed for the workspace to feel like a focused social publishing product. This task should preserve the existing MUI infrastructure and theme preference behavior while making the new product direction available to later page work.

2. Rework the workspace shell and navigation around Home, Create, Publish, Library, Matrix, and Settings.
   The shell should make the primary content loop obvious and keep existing product areas reachable under the new information architecture. This is a review boundary because navigation changes affect every workspace page and onboarding target.

3. Build the Home operational start page.
   Home should summarize next actions, account readiness, drafts, queued jobs, manual handoffs, failed jobs, and recommended templates using existing workspace data. This page should replace the current overview emphasis without adding new backend dependencies.

4. Build the Create center with Ideas, Templates, Drafts, and Agent entry points.
   Create should separate inspiration/templates from real content drafts, giving users a clear path into AI creation and existing content management. This task can use local UI template definitions for the first phase, but it must keep generated/manual contents connected to existing actions.

5. Build the Publish center with list and calendar views.
   Publish should unify schedules and jobs into a Buffer-like queue/calendar operating surface. It should expose status filters for queued, draft/ready, manual handoff, failed, and sent work while reusing the current schedules/jobs data and dialogs.

6. Build the platform Composer overlay.
   Composer should provide a two-column editing and preview surface for platform content, wrapping the current generate and publish-preparation flows where possible. This task is separate because it touches high-risk content creation and publish confirmation behavior.

7. Integrate, review, and validate the refactor.
   Merge the parallel UI branches, resolve conflicts, check responsive behavior, and run the frontend validation commands. This task should also remove temporary worktrees and leave unrelated user changes untouched.
