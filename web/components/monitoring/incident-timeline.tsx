import type { IncidentHistory } from "../../lib/api";
import { confirmedDuration } from "../../lib/history";
import { Timestamp } from "./monitor-row";
import "./incident-timeline.css";

export function IncidentTimeline({ incident, asOf }: { incident: IncidentHistory[number]; asOf: Date }) {
  return (
    <article className="panel incident">
      <div className="incident-title">
        <h3>{incident.reason}</h3>
        <span className={incident.resolved_at ? "up" : "down"}>
          {incident.resolved_at ? "Resolved" : "Open"}
        </span>
      </div>
      <ol>
        <li>First failure <Timestamp value={incident.first_failure_at} /></li>
        <li>Incident opened <Timestamp value={incident.opened_at} /></li>
        {incident.resolved_at && <li className="recovery">Recovered <Timestamp value={incident.resolved_at} /></li>}
      </ol>
      <p>Confirmed duration{!incident.resolved_at && " so far"} <strong>{confirmedDuration(incident, asOf)}</strong></p>
    </article>
  );
}
