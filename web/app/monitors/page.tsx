import { MonitorFeed } from "./monitor-feed";
import "./monitors.css";

export const metadata = {
  title: "Monitors | Pulse",
  description: "Latest monitor results from the local Pulse API.",
};

export default function Monitors() {
  return <MonitorFeed />;
}
