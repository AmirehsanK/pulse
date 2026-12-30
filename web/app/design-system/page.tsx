import type { ReactNode } from "react";
import { IncidentTimeline } from "../../components/monitoring/incident-timeline";
import { MonitorRow } from "../../components/monitoring/monitor-row";
import { StatusBadge } from "../../components/ui/status-badge";
import { Controls } from "./controls";
import { incidents, monitors } from "../../lib/fixtures";
import { ThemeIcon } from "../shell";
import { GuideNavigation } from "./navigation";
import "./guide.css";

export const metadata = {
  title: "Design system | Pulse",
  description: "Theme, color, type, spacing and reading direction in Pulse.",
};

const roles = [
  ["Action", "action"], ["Up", "up"], ["Degraded", "degraded"], ["Down", "down"],
  ["Text", "ink"], ["Secondary", "muted"], ["Surface", "surface"], ["Canvas", "canvas"],
] as const;
const sizes = ["Caption", "Label", "Body", "Section", "Heading", "Title"];
const themes = ["light", "dark"] as const;
const monitor = monitors.healthy;

// Illustrative history ending at the healthy OpenAPI snapshot.
const history = [
  ...Array(13).fill("up"),
  "degraded", "degraded", "down", "down",
  ...Array(7).fill("up"),
];
const end = Date.parse(monitor.last_checked_at);
const start = end - (history.length - 1) * monitor.interval_seconds * 1000;

function utc(time: number) {
  return new Date(time).toISOString().slice(11, 19) + " UTC";
}

function History({ persian }: { persian: boolean }) {
  return (
    <figure className="history" dir="ltr">
      <div className="bars" role="img" aria-label={persian
        ? "۲۴ بررسی از چپ به راست، دو هشدار، دو قطعی و سپس بازیابی"
        : "24 checks from left to right. Two degraded, two down, then recovered."}>
        {history.map((status, index) => <span key={index} className={status} />)}
      </div>
      <figcaption>
        <bdi dir="ltr">{utc(start)}</bdi>
        <bdi dir="ltr">{utc(end)}</bdi>
      </figcaption>
    </figure>
  );
}

function Sample({ persian = false }: { persian?: boolean }) {
  return (
    <article className="panel sample" lang={persian ? "fa" : "en"} dir={persian ? "rtl" : "ltr"}>
      <div className="sample-heading">
        <h3>{persian ? "سرویس پرداخت" : monitor.name}</h3>
        <StatusBadge status={monitor.status} persian={persian} />
      </div>
      <bdi className="host" dir="ltr">{new URL(monitor.url).hostname}</bdi>
      <History persian={persian} />
      <details>
        <summary>
          {persian ? "جزئیات آخرین بررسی" : "Last check details"}
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
            <path d="m6 3 5 5-5 5" fill="none" stroke="currentColor" strokeWidth="1.8" />
          </svg>
        </summary>
        <dl>
          <div><dt>{persian ? "کد پاسخ" : "Status code"}</dt><dd><bdi dir="ltr">HTTP {monitor.last_http_status}</bdi></dd></div>
          <div><dt>{persian ? "زمان پاسخ" : "Latency"}</dt><dd><bdi dir="ltr">{monitor.latency_ms} ms</bdi></dd></div>
          <div><dt>{persian ? "زمان بررسی" : "Checked at"}</dt><dd><bdi dir="ltr">{utc(end)}</bdi></dd></div>
        </dl>
      </details>
    </article>
  );
}

function Pair({ children }: { children: ReactNode }) {
  return (
    <div className="pair">
      {themes.map((mode) => (
        <div key={mode} data-theme={mode}>
          <div className="example-label"><ThemeIcon mode={mode} />{mode}</div>
          {children}
        </div>
      ))}
    </div>
  );
}

export default function DesignSystem() {
  return (
    <div className="guide">
      <GuideNavigation />
      <div>
        <h1>Design system</h1>
        <p>How Pulse presents service health across themes and languages.</p>

        <section aria-labelledby="themes">
          <h2 id="themes" tabIndex={-1}>Themes</h2>
          <p>Compare the same 24 sample checks. Both examples stay fixed when you change the page theme.</p>
          <Pair><Sample /></Pair>
        </section>

        <section aria-labelledby="colors">
          <h2 id="colors" tabIndex={-1}>Color roles</h2>
          <p>Swatches pair light and dark values. Unknown and paused use the secondary text color.</p>
          <div className="panel palette">
            {roles.map(([label, role]) => (
              <div key={role} className="role">
                <div className="chips" aria-hidden="true">
                  {themes.map((mode) => (
                    <span key={mode} data-theme={mode} style={{ backgroundColor: `var(--${role})` }} />
                  ))}
                </div>
                <div>{label}<code>--{role}</code></div>
              </div>
            ))}
          </div>
        </section>

        <section aria-labelledby="typography">
          <h2 id="typography" tabIndex={-1}>Typography</h2>
          <p>Use tabular digits for readings and a fixed-width font for hostnames and times.</p>
          <div className="panel scale">
            {sizes.map((label, index) => (
              <div key={label}>
                <code>--size-{index + 1}</code>
                <span style={{ fontSize: `var(--size-${index + 1})` }}>{label}</span>
              </div>
            ))}
          </div>
        </section>

        <section aria-labelledby="spacing">
          <h2 id="spacing" tabIndex={-1}>Spacing</h2>
          <p>Start with a four-pixel step. Give interactive controls at least 44 pixels in each direction.</p>
          <div className="panel spaces">
            {Array.from({ length: 7 }, (_, index) => (
              <div key={index}>
                <span style={{ blockSize: `var(--space-${index + 1})` }} />
                <code>--space-{index + 1}</code>
              </div>
            ))}
          </div>
        </section>

        <section aria-labelledby="badges">
          <h2 id="badges" tabIndex={-1}>Status badges</h2>
          <p>Place the API status beside the monitor name. Each label has a distinct icon.
            Badges convey information and stay out of the Tab order.</p>
          <Pair>
            <div className="panel specimens examples">
              {[monitors.neverChecked, monitors.healthy, monitors.timeout, monitors.outage, monitors.paused].map(({ status }) => (
                <StatusBadge key={status} status={status} />
              ))}
            </div>
          </Pair>
        </section>

        <section aria-labelledby="controls">
          <h2 id="controls" tabIndex={-1}>Fields &amp; buttons</h2>
          <p>Tab to the required field. Clear it to show its error. Press Tab again, then Enter or
            Space to fill in the sample. The dashboard disables Refresh during a request and while offline.
            Both unavailable buttons are skipped by Tab.</p>
          <Pair><Controls url={monitor.url} /></Pair>
        </section>

        <section aria-labelledby="rows">
          <h2 id="rows" tabIndex={-1}>Monitor rows</h2>
          <p>Compare snapshots of one monitor. A dash means no value was recorded. An overdue check
            keeps the last known status. Tab to a read-only URL to select and copy it.</p>
          <Pair>
            {Object.entries(monitors).map(([key, item]) => (
              <MonitorRow key={key} monitor={item} heading="h3" />
            ))}
          </Pair>
        </section>

        <section aria-labelledby="timeline">
          <h2 id="timeline" tabIndex={-1}>Incident timeline</h2>
          <p>Open History from a monitor with Enter. Confirmed duration starts when the incident opens.
            An open incident shows elapsed time as of the last refresh. Recovery stops the clock.
            These read-only events stay out of the Tab order.</p>
          <Pair>
            {incidents.map((incident) => (
              <IncidentTimeline key={incident.id} incident={incident} asOf={new Date(incident.resolved_at)} />
            ))}
          </Pair>
        </section>

        <section aria-labelledby="rtl">
          <h2 id="rtl" tabIndex={-1}>Persian RTL</h2>
          <p>Open the details in either language. The controls mirror while checks run from oldest to newest, left to right.</p>
          <div className="pair">
            <Sample />
            <Sample persian />
          </div>
        </section>
      </div>
    </div>
  );
}
