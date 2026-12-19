import { useEffect, useState } from "react";
import { findLast } from "remeda";

// A new brief takes one to two minutes: the Google search alone can take a
// minute, then every top page is read. The steps follow that order by time.
const STEPS = [
  { from: 0, text: "Searching Google for your topic" },
  { from: 25, text: "Opening the top pages" },
  { from: 60, text: "Reading what each page covers" },
  { from: 100, text: "Putting the brief together" },
] as const;

/** Shows how far a running brief is, so a long wait does not look stuck. */
export function BriefProgress() {
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const timer = window.setInterval(() => setSeconds((s) => s + 1), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const step = findLast(STEPS, (s) => seconds >= s.from) ?? STEPS[0];
  return (
    <div role="status" className="rounded-md bg-muted px-3 py-2 text-xs">
      <p className="font-medium">
        {step.text}… <span className="text-muted-foreground">{seconds}s</span>
      </p>
      <p className="text-muted-foreground">
        A new brief usually takes 1–2 minutes. You can keep writing.
      </p>
    </div>
  );
}
