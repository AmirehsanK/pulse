import { notFound } from "next/navigation";
import { History } from "./history";
import "./history.css";

export const metadata = {
  title: "Monitor history | Pulse",
  description: "Recent checks, incident detection and recovery in UTC.",
};

export default async function MonitorHistory({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!/^[a-f\d]{8}(?:-[a-f\d]{4}){3}-[a-f\d]{12}$/i.test(id)) notFound();
  return <History key={id} id={id} />;
}
