import type { ReactNode } from "react";
import { Link } from "react-router";

/**
 * Minimal shell: a slim header with the product name and a status readout,
 * plus a main content region. No nav yet — there is nothing to navigate to
 * until the tree lands (tickets 04+). Intentionally quiet per
 * .claude/skills/frontend-design-direction: a SaaS operations tool, not a
 * marketing page.
 */
export function Layout({ children }: { children: ReactNode }) {
  return (
    <div className="app-shell">
      <header className="app-header">
        <Link to="/" className="app-header__title">
          Smart Grid Asset Management
        </Link>
      </header>
      <main className="app-main">{children}</main>
    </div>
  );
}
