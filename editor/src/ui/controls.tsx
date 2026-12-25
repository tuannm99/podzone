import {
  Button,
  Checkbox,
  CommitInput,
  IconButton,
  NativeSelect,
  Slider,
  type ButtonProps,
  type CheckboxProps,
  type CommitInputProps,
  type IconButtonProps,
  type NativeSelectOption,
  type NativeSelectProps,
} from "@metap/ui";
import { cn } from "./cn";
import type { LucideIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

/** The controls of `@metap/ui` in the small size of the panels, and how the panels put them together. */

export function ToolButton({
  icon: Icon,
  label,
  hint = label,
  iconClass,
  ...props
}: {
  icon: LucideIcon;
  label: string;
  hint?: string;
  iconClass?: string;
} & Omit<IconButtonProps, "icon" | "aria-label">) {
  return (
    <IconButton
      type="button"
      variant="ghost"
      aria-label={label}
      title={hint}
      icon={<Icon className={cn("h-[18px] w-[18px]", iconClass)} aria-hidden />}
      {...props}
    />
  );
}

/** A button with words, for less important actions in a panel. */
export const TextButton = ({ className, ...props }: ButtonProps) => (
  <Button
    type="button"
    variant="outline"
    size="sm"
    className={cn("h-auto min-h-8 whitespace-normal py-1 font-normal", className)}
    {...props}
  />
);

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

export const Check = ({
  onChange,
  className,
  ...props
}: Omit<CheckboxProps, "onCheckedChange"> & { onChange: (checked: boolean) => void }) => (
  <Checkbox
    density="compact"
    className={cn("min-h-8", className)}
    onCheckedChange={onChange}
    {...props}
  />
);

export type Choice<T extends string> = NativeSelectOption<T>;

export const Choose = <T extends string>({
  onChange,
  ...props
}: Omit<NativeSelectProps<T>, "onValueChange"> & { onChange: (value: T) => void }) => (
  <NativeSelect density="compact" onValueChange={onChange} {...props} />
);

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
}: NumberProps & Omit<CommitInputProps, "value" | "onCommit">) {
  return (
    <CommitInput
      density="compact"
      type="number"
      min={min}
      max={max}
      value={String(hundredths(value))}
      onCommit={(text) => {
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
        <Slider
          {...props}
          value={hundredths(props.value)}
          aria-label={label}
          disabled={disabled}
          onValueChange={(value) => onChange(value, true)}
        />
      )}
    </div>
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
      <summary
        className={cn(
          "cursor-pointer rounded-sm py-1 text-sm font-medium",
          "focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/30",
        )}
      >
        {title}
      </summary>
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
