import type { ComponentProps } from "react";

type Props = ComponentProps<"button"> & { busy?: boolean };

export function Button({ busy = false, disabled, type = "button", ...props }: Props) {
  return (
    <button className="pulse-button" type={type} disabled={busy || disabled}
      aria-busy={busy} {...props} />
  );
}
