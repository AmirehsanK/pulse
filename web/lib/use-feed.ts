import { useEffect, useRef, useState } from "react";
import { createPoller, type Feed } from "./poll";

// Callers supply a stable read function for the lifetime of the view.
export function useFeed<T>(read: (signal: AbortSignal) => Promise<T>) {
  const [feed, setFeed] = useState<Feed<T>>({ phase: "refreshing" });
  const poll = useRef<ReturnType<typeof createPoller<T>>>(null);
  useEffect(() => {
    const poller = createPoller<T>(read, setFeed);
    poll.current = poller;
    window.addEventListener("offline", poller.offline);
    window.addEventListener("online", poller.refresh);
    if (navigator.onLine) void poller.refresh();
    else poller.offline();
    return () => {
      poller.stop();
      window.removeEventListener("offline", poller.offline);
      window.removeEventListener("online", poller.refresh);
    };
  }, [read]);

  return { feed, poll };
}
