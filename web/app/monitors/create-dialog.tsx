import { useEffect, useRef, useState, type FormEvent } from "react";
import { Button } from "../../components/ui/button";
import { Field } from "../../components/ui/field";
import type { Monitor } from "../../lib/api";
import { monitorClient, MonitorError } from "../../lib/monitor-client";
import { validateMonitor, type Errors } from "../../lib/monitor-form";

type Props = {
  offline: boolean;
  onClose: () => void;
  onCreated: (monitor: Monitor) => void;
};

export function CreateDialog({ offline, onClose, onCreated }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => { dialog.current?.showModal(); }, []);
  useEffect(() => {
    dialog.current?.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus();
  }, [errors]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || offline) return;
    const result = validateMonitor(new FormData(event.currentTarget));
    setFailure("");
    if ("errors" in result) {
      setErrors(result.errors);
      return;
    }
    setErrors({});
    setBusy(true);
    try {
      const monitor = await monitorClient.create(result.config);
      dialog.current?.close();
      onCreated(monitor);
    } catch (error) {
      if (error instanceof MonitorError && error.status === 400 && /url/i.test(error.message)) {
        setErrors({ url: error.message });
      } else {
        setFailure(error instanceof MonitorError && error.status !== 502
          ? error.message : "Creation could not be confirmed. Check the list before retrying.");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <dialog className="panel create-dialog" ref={dialog} aria-labelledby="create-title"
      onCancel={(event) => { if (busy) event.preventDefault(); }} onClose={onClose}>
      <h2 id="create-title">Add monitor</h2>
      <p>Check a trusted HTTP endpoint for a 200 response. Three consecutive failures open an incident.</p>
      <form noValidate onSubmit={submit}>
        <fieldset disabled={busy}>
          <Field label="Monitor name" error={errors.name}
            input={{ name: "name", required: true, dir: "auto", placeholder: "Checkout API" }} />
          <Field label="Endpoint URL" error={errors.url} hint="Use an origin allowed by the API and worker."
            input={{ name: "url", type: "url", dir: "ltr", required: true, placeholder: "https://example.com/health" }} />
          <div className="timing">
            <Field label="Interval (seconds)" error={errors.interval_seconds}
              input={{ name: "interval_seconds", type: "number", min: 2, required: true, defaultValue: 30 }} />
            <Field label="Timeout (seconds)" error={errors.timeout_seconds}
              input={{ name: "timeout_seconds", type: "number", min: 1, required: true, defaultValue: 5 }} />
          </div>
        </fieldset>
        <div role="alert">{offline ? "Reconnect to create this monitor." : failure}</div>
        <div className="actions">
          <Button secondary disabled={busy} onClick={() => dialog.current?.close()}>Cancel</Button>
          <Button type="submit" busy={busy} disabled={offline}>{busy ? "Creating…" : "Create monitor"}</Button>
        </div>
      </form>
    </dialog>
  );
}
