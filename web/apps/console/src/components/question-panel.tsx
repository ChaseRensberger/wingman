import { Checkbox } from "@wingman/core/components/core/checkbox";
import { FieldLabel } from "@wingman/core/components/core/field";
import { RadioGroup, RadioGroupItem } from "@wingman/core/components/core/radio-group";
import { useEffect, useReducer, useRef, useState } from "react";
import type { Question } from "@wingman-actor/client";
import { createQuestionDraft, questionAnswers, reduceQuestionDraft } from "@/lib/questions";
import { Button } from "@wingman/core/components/core/button";
import { Card } from "@wingman/core/components/core/card";
import { Textarea } from "@wingman/core/components/core/textarea";

type Props = {
  questions: Question[];
  onReply: (id: string, status: "answered" | "dismissed", answers?: string[][]) => Promise<void>;
  onAbort?: () => void;
};

export function QuestionPanel({ questions, onReply, onAbort }: Props) {
  const question = questions[0];
  if (!question) return null;
  return (
    <div
      className="min-h-0 shrink-0 px-3 pb-3 sm:px-4 sm:pb-4"
      role="region"
      aria-label="Questions awaiting your answer"
    >
      <QuestionForm
        key={question.id}
        question={question}
        pendingCount={questions.length}
        onReply={onReply}
        onAbort={onAbort}
      />
    </div>
  );
}

function QuestionForm({
  question,
  pendingCount,
  onReply,
  onAbort,
}: {
  question: Question;
  pendingCount: number;
  onReply: Props["onReply"];
  onAbort: Props["onAbort"];
}) {
  const [draft, dispatch] = useReducer(
    reduceQuestionDraft,
    question.questions,
    createQuestionDraft,
  );
  const [replying, setReplying] = useState(false);
  const [error, setError] = useState("");
  const headingRef = useRef<HTMLLegendElement>(null);
  const { index, prompts } = draft;
  const { prompt, selected, custom } = prompts[index];
  const answers = questionAnswers(draft);
  const last = index === prompts.length - 1;
  const canContinue = answers[index].length > 0;
  const canSubmit = answers.every((answer) => answer.length > 0);

  useEffect(() => {
    headingRef.current?.focus();
  }, [index]);

  async function reply(status: "answered" | "dismissed") {
    if (replying || (status === "answered" && !canSubmit)) return;
    setReplying(true);
    setError("");
    try {
      await onReply(question.id, status, status === "answered" ? answers : undefined);
    } catch (error) {
      setError(error instanceof Error ? error.message : "Could not submit your answer");
    } finally {
      setReplying(false);
    }
  }

  const options = prompt.options?.map((option, optionIndex) => {
    const id = `${question.id}-${index}-${optionIndex}`;
    const checked = selected.includes(option.label);
    return (
      <FieldLabel
        key={option.label}
        htmlFor={id}
        className={`w-full cursor-pointer items-start gap-3 rounded-sm border p-3 transition-colors ${checked ? "border-link bg-accent" : "border-input hover:bg-muted"}`}
      >
        {prompt.multiple ? (
          <Checkbox
            id={id}
            name={`${question.id}-${index}`}
            value={option.label}
            checked={checked}
            disabled={replying}
            onCheckedChange={() => dispatch({ type: "select", label: option.label })}
            className="mt-0.5"
          />
        ) : (
          <RadioGroupItem id={id} value={option.label} className="mt-0.5" />
        )}
        <span className="min-w-0 break-words">
          {option.label}
          <span className="mt-0.5 block text-xs font-normal text-muted-foreground">
            {option.description}
          </span>
        </span>
      </FieldLabel>
    );
  });

  return (
    <Card className="mx-auto max-w-4xl gap-0 overflow-hidden p-0">
      <form
        aria-busy={replying}
        className="flex max-h-[60dvh] min-h-0 flex-col text-sm"
        onSubmit={(event) => {
          event.preventDefault();
          if (last) void reply("answered");
          else if (!replying && canContinue) dispatch({ type: "next" });
        }}
      >
        <div className="flex items-center justify-between gap-3 border-b px-4 py-3">
          <span className="text-xs font-medium text-muted-foreground">
            Question {index + 1} of {prompts.length}
            {pendingCount > 1 &&
              ` · ${pendingCount - 1} more request${pendingCount > 2 ? "s" : ""} waiting`}
          </span>
        </div>
        <div className="min-h-0 overflow-y-auto p-4">
          <fieldset key={index} disabled={replying} className="w-full min-w-0 space-y-3">
            <legend ref={headingRef} tabIndex={-1} className="w-full space-y-1 outline-none">
              <span className="block text-base font-medium break-words">{prompt.question}</span>
            </legend>
            {options?.length ? (
              prompt.multiple ? (
                <div className="grid gap-2">{options}</div>
              ) : (
                <RadioGroup
                  name={`${question.id}-${index}`}
                  aria-label={prompt.question}
                  disabled={replying}
                  value={selected[0] ?? null}
                  onValueChange={(value) => {
                    if (typeof value === "string") dispatch({ type: "select", label: value });
                  }}
                >
                  {options}
                </RadioGroup>
              )
            ) : null}
            <Textarea
              aria-label="Type your own answer"
              value={custom}
              placeholder="Type your own answer"
              className="min-h-16 max-h-40 resize-y"
              onChange={(event) => dispatch({ type: "custom", text: event.target.value })}
            />
          </fieldset>
          {error && (
            <p role="alert" className="mt-3 text-destructive">
              {error}
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-3">
          <div className="flex gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={replying}
              onClick={() => void reply("dismissed")}
            >
              Dismiss
            </Button>
            {onAbort && (
              <Button type="button" variant="ghost" size="sm" disabled={replying} onClick={onAbort}>
                Stop run
              </Button>
            )}
          </div>
          <div className="flex gap-2">
            {index > 0 && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={replying}
                onClick={() => dispatch({ type: "back" })}
              >
                Back
              </Button>
            )}
            <Button
              type="submit"
              size="sm"
              disabled={replying || (last ? !canSubmit : !canContinue)}
            >
              {last ? "Submit answers" : "Next"}
            </Button>
          </div>
        </div>
      </form>
    </Card>
  );
}
