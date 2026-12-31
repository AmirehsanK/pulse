import { useEffect, useRef, useState, type FormEvent } from "react";
import { Button } from "../../components/ui/button";
import { Field } from "../../components/ui/field";
import type { Monitor } from "../../lib/api";
import { monitorClient, MonitorError } from "../../lib/monitor-client";
import { changedSettings, validateMonitor, type Errors } from "../../lib/monitor-form";

type Props = {
  monitor?: Monitor;
  offline: boolean;
  onClose: () => void;
  onSaved: (monitor: Monitor) => void;
  onDeleted: (monitor: Monitor) => void;
};

// The API has no version token. Check the saved configuration immediately
// before writing and send only edited fields to avoid replacing unrelated edits.
async function checkCurrent(saved: Monitor) {
  const current = await monitorClient.get(saved.id);
  return Object.keys(changedSettings(saved, current)).length === 0;
}

const conflict = "Settings changed elsewhere. Copy your edits, then close, refresh and reopen Settings.";

function failureMessage(error: unknown, action: string) {
  if (error instanceof MonitorError) {
    if (error.status === 404) return "This monitor no longer exists. Close Settings and refresh the list.";
    if (error.status !== 502) return error.message;
  }
  return `${action} could not be confirmed. Check the list before retrying.`;
}

export function MonitorDialog({ monitor, offline, onClose, onSaved, onDeleted }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const confirmation = useRef<HTMLDialogElement>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState("");
  const [deleteError, setDeleteError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => { dialog.current?.showModal(); }, []);
  useEffect(() => {
    dialog.current?.querySelector<HTMLInputElement>('[aria-invalid="true"]')?.focus();
  }, [errors]);

  function close() {
    dialog.current?.close();
    onClose();
  }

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
      let saved: Monitor;
      if (monitor) {
        const patch = changedSettings(monitor, result.config);
        if (!Object.keys(patch).length) {
          setFailure("No settings have changed.");
          return;
        }
        if (!await checkCurrent(monitor)) {
          setFailure(conflict);
          return;
        }
        saved = await monitorClient.update(monitor.id, patch);
      } else {
        saved = await monitorClient.create(result.config);
      }
      close();
      onSaved(saved);
    } catch (error) {
      if (error instanceof MonitorError && error.status === 400 && /url/i.test(error.message)) {
        setErrors({ url: error.message });
      } else {
        setFailure(failureMessage(error, monitor ? "Update" : "Creation"));
      }
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!monitor || offline || busy) return;
    setBusy(true);
    setDeleteError("");
    try {
      if (!await checkCurrent(monitor)) {
        setDeleteError(conflict);
        return;
      }
      await monitorClient.remove(monitor.id);
      confirmation.current?.close();
      close();
      onDeleted(monitor);
    } catch (error) {
      setDeleteError(failureMessage(error, "Deletion"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <dialog className="panel monitor-dialog" ref={dialog} aria-labelledby="monitor-title"
        onCancel={(event) => { event.preventDefault(); if (!busy) close(); }}>
        <h2 id="monitor-title">{monitor ? "Monitor settings" : "Add monitor"}</h2>
        <p>{monitor
          ? "Changing the URL or expected status discards the pending check. Enabled monitors without an open incident return to Unknown until the next check, due immediately. Paused monitors stay paused. Only a successful check closes an incident."
          : "Check a trusted HTTP endpoint for a 200 response. Three consecutive failures open an incident."}</p>
        <form noValidate onSubmit={submit}>
          <fieldset disabled={busy}>
            <Field label="Monitor name" error={errors.name}
              input={{ name: "name", required: true, dir: "auto", defaultValue: monitor?.name, placeholder: "Checkout API" }} />
            <Field label="Endpoint URL" error={errors.url} hint="Use an origin allowed by the API and worker."
              input={{ name: "url", type: "url", dir: "ltr", required: true, defaultValue: monitor?.url,
                placeholder: "https://example.com/health" }} />
            <div className="timing">
              <Field label="Interval (seconds)" error={errors.interval_seconds}
                input={{ name: "interval_seconds", type: "number", min: 2, required: true, defaultValue: monitor?.interval_seconds ?? 30 }} />
              <Field label="Timeout (seconds)" error={errors.timeout_seconds}
                input={{ name: "timeout_seconds", type: "number", min: 1, required: true, defaultValue: monitor?.timeout_seconds ?? 5 }} />
              {monitor && (
                <>
                  <Field label="Expected HTTP status" error={errors.expected_status}
                    input={{ name: "expected_status", type: "number", min: 100, max: 599, required: true,
                      defaultValue: monitor.expected_status }} />
                  <Field label="Failure threshold" error={errors.failure_threshold} hint="Consecutive failures to open an incident."
                    input={{ name: "failure_threshold", type: "number", min: 1, required: true,
                      defaultValue: monitor.failure_threshold }} />
                </>
              )}
            </div>
          </fieldset>
          <div role="alert">{offline ? "Reconnect to save this monitor." : failure}</div>
          <div className="actions">
            <Button secondary disabled={busy} onClick={close}>Cancel</Button>
            <Button type="submit" busy={busy} disabled={offline}>
              {monitor ? (busy ? "Saving…" : "Save changes") : (busy ? "Creating…" : "Create monitor")}
            </Button>
          </div>
        </form>
        {monitor && (
          <div className="delete-action">
            <Button secondary disabled={offline || busy} onClick={() => {
              setDeleteError("");
              confirmation.current?.showModal();
            }}>Delete monitor</Button>
          </div>
        )}
      </dialog>
      {monitor && (
        <dialog className="panel monitor-dialog confirm-delete" ref={confirmation} aria-labelledby="delete-title"
          aria-describedby="delete-impact" onCancel={(event) => { if (busy) event.preventDefault(); }}>
          <h2 id="delete-title">Delete <bdi>{monitor.name}</bdi>?</h2>
          <p id="delete-impact">This permanently deletes the monitor and all its checks, incidents and alerts.
            You cannot undo this action.</p>
          <div role="alert">{offline ? "Reconnect to delete this monitor." : deleteError}</div>
          <div className="actions">
            <Button secondary disabled={busy} onClick={() => confirmation.current?.close()}>Cancel</Button>
            <Button busy={busy} disabled={offline} onClick={remove}>
              {busy ? "Deleting…" : "Permanently delete"}
            </Button>
          </div>
        </dialog>
      )}
    </>
  );
}
