import type { ComponentProps } from "react";

type Props = ComponentProps<"button"> & { busy?: boolean; secondary?: boolean };

export function Button({ busy = false, secondary, disabled, type = "button", ...props }: Props) {
  return (
    <button className={secondary ? "pulse-button secondary" : "pulse-button"} type={type} disabled={busy || disabled}
      aria-busy={busy} {...props} />
  );
}
