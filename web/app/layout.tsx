import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Header } from "./shell";
import "../styles/tokens/primitives.css";
import "../styles/tokens/semantic.css";
import "../styles/tokens/components.css";
import "./globals.css";

export const metadata: Metadata = {
  title: "Monitor snapshots | Pulse",
  description: "Examples from the Pulse monitor API contract.",
};

// Apply only an explicit preference before the first paint. With no override
// CSS follows the system, including changes while the page is open.
const initialTheme = `
  try {
    const theme = localStorage.getItem("pulse.theme");
    if (theme === "light" || theme === "dark") document.documentElement.dataset.theme = theme;
  } catch {}
`;

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head><script dangerouslySetInnerHTML={{ __html: initialTheme }} /></head>
      <body>
        <Header />
        <main id="content" tabIndex={-1}>{children}</main>
      </body>
    </html>
  );
}
