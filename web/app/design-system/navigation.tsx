"use client";

import { useEffect, useState } from "react";

const sections = [
  ["themes", "Themes", "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Zm0 0v18m4-16v14m3-12v10"],
  ["colors", "Color roles", "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z"],
  ["typography", "Typography", "M2 19 8 4l6 15M4 14h8m10 5v-8c0-3-6-3-6 0m6 3h-4a2.5 2.5 0 0 0 0 5c2 0 4-1 4-3"],
  ["spacing", "Spacing", "M3 4v16M21 4v16M6 12h12m-9-3-3 3 3 3m6-6 3 3-3 3"],
  ["badges", "Status badges", "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Zm-13 0 3 3 5-6"],
  ["controls", "Fields & buttons", "M3 5h18v14H3zM7 9v6m4-3h6"],
  ["rows", "Monitor rows", "M3 4h18v6H3zM3 14h18v6H3z"],
  ["timeline", "Incident timeline", "M5 4v16M10 4h10M10 12h7M10 20h10"],
  ["rtl", "Persian RTL", "M2 5h12M8 2v3M5 8l6 7m1-10c0 5-5 10-10 12m10 4 5-12 5 12m-8-4h6"],
] as const;

export function GuideNavigation() {
  const [active, setActive] = useState<string>("themes");
  useEffect(() => {
    const targets = sections.map(([id]) => document.getElementById(id)!);
    function update() {
      const bottom = window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1;
      const visible = targets.filter((section) => section.getBoundingClientRect().top <= 96);
      const anchor = targets.find((section) => "#" + section.id === location.hash);
      const atEnd = anchor && anchor.getBoundingClientRect().top >= 0 ? anchor : targets.at(-1);
      setActive((bottom ? atEnd : visible.at(-1))?.id ?? "themes");
    }
    update();
    window.addEventListener("scroll", update, { passive: true });
    window.addEventListener("resize", update);
    window.addEventListener("hashchange", update);
    return () => {
      window.removeEventListener("scroll", update);
      window.removeEventListener("resize", update);
      window.removeEventListener("hashchange", update);
    };
  }, []);

  return (
    <nav className="guide-nav" aria-label="On this page">
      <p>On this page</p>
      {sections.map(([id, label, icon]) => (
        <a key={id} href={`#${id}`} aria-current={active === id ? "location" : undefined}>
          <svg width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.7"
            strokeLinecap="round" strokeLinejoin="round" viewBox="0 0 24 24" aria-hidden="true">
            <path d={icon} />
          </svg>
          {label}
        </a>
      ))}
    </nav>
  );
}
