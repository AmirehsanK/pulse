import type { Metadata } from "next";
import type { ReactNode } from "react";
import "./preview.css";

export const metadata: Metadata = {
  title: "Monitor snapshots | Pulse",
  description: "Examples from the Pulse monitor API contract.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
