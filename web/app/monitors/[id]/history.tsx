"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { IncidentTimeline } from "../../../components/monitoring/incident-timeline";
import { Timestamp } from "../../../components/monitoring/monitor-row";
import { Button } from "../../../components/ui/button";
import { StatusBadge } from "../../../components/ui/status-badge";
import type { CheckPage } from "../../../lib/api";
import { appendChecks, resultLabel } from "../../../lib/history";
import { monitorClient } from "../../../lib/monitor-client";
import { useFeed } from "../../../lib/use-feed";

const limit = 10;

function Checks({ id, latest, offline }: { id: string; latest: CheckPage; offline: boolean }) {
  // Pin the first page while paging. Replacing it on each poll would skip
  // observations between the new first page and the saved cursor.
  const [snapshot, setSnapshot] = useState<CheckPage>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const request = useRef<AbortController>(null);
  const page = snapshot ?? latest;
  useEffect(() => () => request.current?.abort(), []);

  async function loadOlder() {
    const before = page.next_before;
    if (before === null || busy) return;
    const controller = new AbortController();
    request.current = controller;
    setSnapshot(page);
    setBusy(true);
    setFailed(false);
    try {
      const older = await monitorClient.checks(id, { before, limit }, controller.signal);
      setSnapshot(appendChecks(page, older));
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section aria-labelledby="checks">
      <h2 id="checks">{snapshot ? "Check history" : "Recent checks"}</h2>
      <div className="panel observations">
        {snapshot && (
          <div className="snapshot-note">
            <p>Browsing a fixed set of checks.</p>
            <Button secondary disabled={busy} onClick={() => { setSnapshot(undefined); setFailed(false); }}>
              Back to latest
            </Button>
          </div>
        )}
        {!page.checks.length && <p className="history-empty">No observations recorded yet.</p>}
        <ol>
          {page.checks.map((check) => (
            <li key={check.job_id}>
              <strong className={check.outcome === "success" ? "up" : "down"}>
                {check.http_status !== null && (check.outcome === "success" ? "Success · " : "Failure · ")}
                {resultLabel(check)}
              </strong>
              <Timestamp value={check.checked_at} />
              <span>Latency {check.latency_ms === null ? "—" : check.latency_ms + " ms"}</span>
              {check.error_message && <p>{check.error_message}</p>}
            </li>
          ))}
        </ol>
        {failed && <p role="alert">Could not load older checks. Try again.</p>}
        {page.next_before !== null && (
          <Button secondary busy={busy} disabled={offline} onClick={loadOlder}>
            {busy ? "Loading…" : "Load older checks"}
          </Button>
        )}
      </div>
    </section>
  );
}

export function History({ id }: { id: string }) {
  const read = useCallback(async (signal: AbortSignal) => {
    const [monitor, latest, incidents] = await Promise.all([
      monitorClient.get(id, signal),
      monitorClient.checks(id, { limit }, signal),
      monitorClient.incidents(id, signal),
    ]);
    return { monitor, latest, incidents };
  }, [id]);
  const { feed: { data, phase, refreshedAt }, poll } = useFeed(read);
  const offline = phase === "offline";

  return (
    <div className="monitor-history">
      <div className="history-nav">
        <Link href="/monitors">← All monitors</Link>
        <Button secondary busy={phase === "refreshing"} disabled={offline} onClick={() => poll.current?.refresh()}>
          {phase === "refreshing" ? "Refreshing…" : "Refresh"}
        </Button>
      </div>
      <div role="status">
        {!data && phase === "refreshing" && <p>Loading history…</p>}
        {(offline || phase === "failed") && (
          <p className="connection-note">
            {offline ? "Browser offline. Reconnect to refresh." : "Could not refresh history. Retrying automatically."}
            {data && " Showing the last successful update."}
          </p>
        )}
      </div>
      {data && refreshedAt && (
        <>
          <div className="history-title">
            <h1><bdi>{data.monitor.name}</bdi></h1>
            <StatusBadge status={data.monitor.status} />
            {data.monitor.stale && <span className="overdue">Check overdue</span>}
          </div>
          <code dir="ltr">{data.monitor.url}</code>
          <p>Last updated <Timestamp value={refreshedAt.toISOString()} /></p>
          <div className="history-columns">
            <section aria-labelledby="incidents">
              <h2 id="incidents">Incident timeline</h2>
              {!data.incidents.length && <p className="panel history-empty">No incidents recorded.</p>}
              {data.incidents.map((incident) => (
                <IncidentTimeline key={incident.id} incident={incident} asOf={refreshedAt} />
              ))}
            </section>
            <Checks id={id} latest={data.latest} offline={offline} />
          </div>
        </>
      )}
    </div>
  );
}
