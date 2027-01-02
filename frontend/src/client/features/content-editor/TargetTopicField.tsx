import { useState } from "react";
import { Input } from "@/client/components/ui/input";
import {
  MAX_TARGET_TOPICS,
  MAX_TARGET_TOPICS_CHARACTERS,
  parseTargetTopics,
} from "./target-topics";

/** The draft's target topics as removable chips; the first one is scored. */
export function TargetTopicField({
  value,
  disabled,
  onChange,
}: {
  value: string;
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  const topics = parseTargetTopics(value);
  const [input, setInput] = useState("");
  const [tooLong, setTooLong] = useState(false);
  const add = (typed: string) => {
    const next = parseTargetTopics([...topics, typed].join(",")).join(", ");
    // The server refuses a longer list, and then no edit would save at all.
    if (next.length > MAX_TARGET_TOPICS_CHARACTERS) {
      setInput(typed.replace(/[\n,]+$/u, ""));
      setTooLong(true);
      return;
    }
    if (next !== topics.join(", ")) onChange(next);
    setInput("");
    setTooLong(false);
  };
  return (
    <>
      <div className="flex min-h-9 flex-wrap items-center gap-1 rounded-xl border px-2 py-1">
        {topics.map((topic) => (
          <span
            key={topic.toLocaleLowerCase()}
            className="rounded-full bg-muted px-2 py-1 text-xs"
          >
            {topic}
            <button
              type="button"
              className="ml-1"
              aria-label={`Remove ${topic}`}
              disabled={disabled}
              onClick={() => {
                onChange(topics.filter((item) => item !== topic).join(", "));
                setTooLong(false);
              }}
            >
              ×
            </button>
          </span>
        ))}
        <Input
          id="content-draft-keyword"
          disabled={disabled || topics.length >= MAX_TARGET_TOPICS}
          maxLength={MAX_TARGET_TOPICS_CHARACTERS}
          value={input}
          onChange={(event) => {
            const typed = event.target.value;
            if (/[\n,]/u.test(typed)) return add(typed);
            setInput(typed);
            setTooLong(false);
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              add(input);
            }
          }}
          onBlur={() => add(input)}
          placeholder={
            topics.length ? "Add another topic" : "e.g. technical SEO"
          }
          aria-label="Target topics"
          className="h-7 min-w-40 flex-1 border-0 px-1 shadow-none"
        />
      </div>
      {tooLong ? (
        <p role="alert" className="w-full text-xs text-destructive">
          Topics can hold {MAX_TARGET_TOPICS_CHARACTERS} characters in all.
          Shorten this one or remove another.
        </p>
      ) : null}
    </>
  );
}
