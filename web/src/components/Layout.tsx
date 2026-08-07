import type { ReactNode } from "react";
import { Link } from "react-router";

/**
 * Minimal shell: a slim header with the product name, a two-item nav (ticket
 * 09 adds the second item once there is a second screen to reach), and a
 * main content region. Intentionally quiet per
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
        <nav className="app-nav" aria-label="Primary">
          <Link to="/">Import</Link>
          <Link to="/explorer">Explorer</Link>
        </nav>
      </header>
      <main className="app-main">{children}</main>
    </div>
  );
}
