"use client";

import { useState } from "react";
import { Button } from "../../components/ui/button";
import { Field } from "../../components/ui/field";

export function Controls({ url }: { url: string }) {
  const [value, setValue] = useState("");
  const error = !value.trim() ? "Enter an endpoint URL."
    : !URL.canParse(value) ? "Enter a complete URL including the scheme." : undefined;
  return (
    <div className="panel specimens">
      <Field label="Endpoint URL" input={{
        dir: "ltr", type: "url", required: true, value,
        onChange: (event) => setValue(event.target.value),
      }}
        hint="Sample only. No request will be sent."
        error={error} />
      <div className="examples">
        <Button onClick={() => setValue(url)}>Use sample URL</Button>
        <Button busy>Refreshing…</Button>
        <Button disabled>Refresh</Button>
      </div>
    </div>
  );
}
