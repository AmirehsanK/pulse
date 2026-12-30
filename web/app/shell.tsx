"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

const modes = ["system", "light", "dark"] as const;
type Mode = (typeof modes)[number];

export function ThemeIcon({ mode }: { mode: Mode }) {
  return (
    <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24"
      fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      {mode === "light" ? (
        <>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5" />
        </>
      ) : mode === "dark" ? (
        <path d="M20.5 14A9 9 0 0 1 10 3.5 9 9 0 1 0 20.5 14Z" />
      ) : (
        <path d="M4 4h16a1 1 0 0 1 1 1v11H3V5a1 1 0 0 1 1-1ZM12 16v4m-4 0h8" />
      )}
    </svg>
  );
}

function ThemePicker() {
  const [selected, setSelected] = useState("system");
  useEffect(() => {
    setSelected(document.documentElement.dataset.theme ?? "system");
  }, []);

  function choose(mode: Mode) {
    setSelected(mode);
    const root = document.documentElement;
    if (mode === "system") delete root.dataset.theme;
    else root.dataset.theme = mode;
    try {
      if (mode === "system") localStorage.removeItem("pulse.theme");
      else localStorage.setItem("pulse.theme", mode);
    } catch {
      // The selection still works in this document when storage is disabled.
    }
  }

  return (
    <fieldset className="theme-picker">
      <legend className="visually-hidden">Color theme</legend>
      {modes.map((mode) => (
        <label key={mode} title={mode}>
          <input type="radio" name="theme" value={mode} className="visually-hidden"
            checked={selected === mode} onChange={() => choose(mode)} />
          <ThemeIcon mode={mode} />
          <span>{mode}</span>
        </label>
      ))}
    </fieldset>
  );
}

export function Header() {
  const path = usePathname();
  return (
    <header className="site-header">
      <a className="skip" href="#content">Skip to content</a>
      <div className="bar">
        <Link className="brand" href="/monitors">
          <svg width="35" height="32" viewBox="0 0 35 32" aria-hidden="true">
            <path d="M2 16h8l5-13 6 26 5-13h7" fill="none" stroke="currentColor"
              strokeWidth="3" strokeLinejoin="round" strokeLinecap="round" />
          </svg>
          Pulse
        </Link>
        <nav aria-label="Main">
          <Link href="/monitors" aria-current={path === "/monitors" || path.startsWith("/monitors/") ? "page" : undefined}>Monitors</Link>
          <Link href="/" aria-current={path === "/" ? "page" : undefined}>Snapshots</Link>
          <Link href="/design-system" aria-current={path === "/design-system" ? "page" : undefined}>
            Design system
          </Link>
        </nav>
        <ThemePicker />
      </div>
    </header>
  );
}
