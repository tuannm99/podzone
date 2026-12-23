import { cn } from "./cn";
import type { LucideIcon } from "lucide-react";
import { useEffect, useRef, type ComponentProps, type ReactNode } from "react";

/** Small controls for the panels. Those of `@metap/ui` are for forms and need more room. */

const FOCUS = "focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring";

const CONTROL = cn(
  "h-8 w-full min-w-0 rounded-md border border-input bg-background px-2 text-sm text-foreground",
  "disabled:bg-muted disabled:text-muted-foreground",
  FOCUS,
);

export function ToolButton({
  icon: Icon,
  label,
  hint = label,
  pressed,
  iconClass,
  className,
  ...props
}: {
  icon: LucideIcon;
  label: string;
  hint?: string;
  pressed?: boolean;
  iconClass?: string;
} & Omit<ComponentProps<"button">, "children">) {
  return (
    <button
      type="button"
      aria-label={label}
      title={hint}
      aria-pressed={pressed}
      className={cn(
        "inline-grid h-9 w-9 flex-none place-items-center rounded-md disabled:opacity-40",
        "[&:enabled:hover:not([aria-pressed=true])]:bg-accent aria-pressed:bg-primary aria-pressed:text-primary-foreground",
        FOCUS,
        className,
      )}
      {...props}
    >
      <Icon className={cn("h-[18px] w-[18px]", iconClass)} aria-hidden />
    </button>
  );
}

/** A button with words, for less important actions in a panel. */
export function TextButton({ className, ...props }: ComponentProps<"button">) {
  return (
    <button
      type="button"
      className={cn(
        "inline-flex min-h-8 items-center gap-1 rounded-md border border-input px-2.5 py-1 text-sm",
        "enabled:hover:bg-accent disabled:opacity-40 aria-pressed:border-primary",
        "aria-pressed:bg-primary/10 aria-pressed:text-primary",
        FOCUS,
        className,
      )}
      {...props}
    />
  );
}

export function Field({
  label,
  className,
  children,
}: {
  label: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <label className={cn("flex min-w-0 flex-col gap-1 text-xs text-muted-foreground", className)}>
      {label}
      {children}
    </label>
  );
}

export function Check({
  label,
  checked,
  onChange,
  className,
  ...props
}: {
  label: ReactNode;
  checked: boolean;
  onChange: (checked: boolean) => void;
} & Omit<ComponentProps<"input">, "onChange">) {
  return (
    <label className={cn("flex min-h-8 items-center gap-2 text-sm", className)}>
      <input
        type="checkbox"
        className={cn("h-4 w-4 flex-none accent-primary", FOCUS)}
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
        {...props}
      />
      {label}
    </label>
  );
}

export type Choice<T extends string> = { value: T; label: string };

export function Choose<T extends string>({
  value,
  options,
  onChange,
  placeholder,
  className,
  ...props
}: {
  value: T | "";
  options: Choice<T>[];
  onChange: (value: T) => void;
  /** What is shown when nothing is chosen. */
  placeholder?: string;
} & Omit<ComponentProps<"select">, "onChange" | "value">) {
  return (
    <select
      className={cn(CONTROL, className)}
      value={value}
      onChange={(event) => onChange(event.target.value as T)}
      {...props}
    >
      {placeholder !== undefined && (
        <option value="" disabled={value !== ""}>
          {placeholder}
        </option>
      )}
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}

/**
 * An input whose value is taken when somebody has finished typing: with Enter, with the arrows of a number,
 * or by going on to something else. React only has an event for each letter.
 */
export function TypedInput({
  shown,
  onDone,
  className,
  ...props
}: { shown: string; onDone: (text: string) => void } & Omit<
  ComponentProps<"input">,
  "value" | "defaultValue" | "onChange"
>) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current) ref.current.value = shown;
  }, [shown]);
  useEffect(() => {
    const input = ref.current;
    if (!input) return;
    const done = () => {
      const { value } = input;
      // It may be refused or changed, and then the effect above shows the new value.
      input.value = shown;
      onDone(value);
    };
    input.addEventListener("change", done);
    return () => input.removeEventListener("change", done);
  });
  return <input ref={ref} className={cn(CONTROL, className)} defaultValue={shown} {...props} />;
}

type NumberProps = {
  value: number;
  min?: number;
  max?: number;
  step?: number;
  onDone: (value: number) => void;
};

const hundredths = (value: number) => Math.round(value * 100) / 100;

/** The number of the text if it is one, in the range. */
export function numberIn(text: string, min = -Infinity, max = Infinity): number | undefined {
  const value = Number(text);
  if (!text.trim() || !Number.isFinite(value)) return undefined;
  return Math.min(Math.max(value, min), max);
}

export function NumberInput({
  value,
  min,
  max,
  onDone,
  ...props
}: NumberProps & Omit<ComponentProps<"input">, "value" | "onChange">) {
  return (
    <TypedInput
      type="number"
      min={min}
      max={max}
      shown={String(hundredths(value))}
      onDone={(text) => {
        const number = numberIn(text, min, max);
        if (number !== undefined) onDone(number);
      }}
      {...props}
    />
  );
}

/** `merge` is true for the steps of a slider, which are one step of the history. */
export type OnNumber = (value: number, merge: boolean) => void;

export function NumberField({
  label,
  slider = false,
  onChange,
  disabled,
  ...props
}: { label: string; slider?: boolean; disabled?: boolean; onChange: OnNumber } & Omit<
  NumberProps,
  "onDone"
>) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Field label={label}>
        <NumberInput {...props} disabled={disabled} onDone={(value) => onChange(value, false)} />
      </Field>
      {slider && (
        <Slider {...props} label={label} disabled={disabled} onChange={(v) => onChange(v, true)} />
      )}
    </div>
  );
}

export function Slider({
  label,
  value,
  onChange,
  ...props
}: { label: string; value: number; onChange: (value: number) => void } & Omit<
  ComponentProps<"input">,
  "onChange" | "value"
>) {
  return (
    <input
      type="range"
      className={cn("m-0 w-full accent-primary", FOCUS)}
      aria-label={label}
      value={hundredths(value)}
      onChange={(event) => onChange(Number(event.target.value))}
      {...props}
    />
  );
}

/** A part of the settings that can be closed. */
export function Section({
  title,
  open,
  children,
}: {
  title: string;
  open?: boolean;
  children: ReactNode;
}) {
  return (
    <details className="border-t border-border pt-2" open={open}>
      <summary className={cn("cursor-pointer py-1 text-sm font-medium", FOCUS)}>{title}</summary>
      <div className="mt-1 flex flex-col gap-2">{children}</div>
    </details>
  );
}

export function Row({ two = false, children }: { two?: boolean; children: ReactNode }) {
  return (
    <div className={cn("grid items-end gap-2", two ? "grid-cols-2" : "grid-cols-3")}>
      {children}
    </div>
  );
}

export const Note = ({ className, ...props }: ComponentProps<"p">) => (
  <p className={cn("text-sm text-muted-foreground", className)} {...props} />
);
