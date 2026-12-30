import { useId, type ComponentProps } from "react";

type Props = {
  label: string;
  hint?: string;
  error?: string;
} & (
  | { textarea: ComponentProps<"textarea"> }
  | { input: ComponentProps<"input"> }
);

export function Field({ label, hint, error, ...control }: Props) {
  const id = useId();
  const attributes = {
    id,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": error || hint ? id + "-message" : undefined,
  };
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {"textarea" in control
        ? <textarea {...control.textarea} {...attributes} />
        : <input {...control.input} {...attributes} />}
      {(error || hint) && <span id={id + "-message"} aria-live="polite">{error || hint}</span>}
    </div>
  );
}
