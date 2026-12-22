import { useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { formatDuration, parseDuration } from "../lib/duration";

export function Section({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <section className="st-section">
      {title && <h2>{title}</h2>}
      <div className="st-group">{children}</div>
    </section>
  );
}

type FeatureCardProps = {
  icon: ReactNode;
  title: string;
  description: string;
  /** sem `checked`, o cartão não tem interruptor (sempre ligado) */
  checked?: boolean;
  onChange?: (v: boolean) => void;
  /** abre já com as opções à mostra (ex.: falta escolher algo) */
  defaultOpen?: boolean;
  children?: ReactNode;
};

const Chevron = () => (
  <svg className="st-card-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="m9 5 7 7-7 7" />
  </svg>
);

/** Uma aba do app: ícone, nome, interruptor e, ao abrir a seta, as opções dela. Ligar a aba já abre as opções. */
export function FeatureCard({ icon, title, description, checked, onChange, defaultOpen = false, children }: FeatureCardProps) {
  const on = checked ?? true;
  const [open, setOpen] = useState(defaultOpen);
  const expandable = on && !!children;
  const head = (
    <>
      <span className="st-card-icon">{icon}</span>
      <div className="st-card-text">
        <h3>{title}</h3>
        <p>{description}</p>
      </div>
      {expandable && <Chevron />}
    </>
  );
  return (
    <section className="st-card" data-on={on}>
      <header className="st-card-head">
        {expandable ? (
          <button className="st-card-main" aria-expanded={open} onClick={() => setOpen(!open)}>
            {head}
          </button>
        ) : (
          <div className="st-card-main">{head}</div>
        )}
        {onChange && (
          <Toggle
            checked={on}
            onChange={(v) => {
              onChange(v);
              setOpen(v && !!children);
            }}
          />
        )}
      </header>
      {expandable && open && <div className="st-card-body">{children}</div>}
    </section>
  );
}

export function Row({ label, hint, children }: { label: string; hint?: string; children?: ReactNode }) {
  return (
    <div className="st-row">
      <div className="st-label">
        <span>{label}</span>
        {hint && <small>{hint}</small>}
      </div>
      {children && <div className="st-control">{children}</div>}
    </div>
  );
}

type Option<T extends string> = { value: T; label: string; disabled?: boolean; title?: string };

export function Segmented<T extends string>({ value, options, onChange }: { value: T; options: Option<T>[]; onChange: (v: T) => void }) {
  return (
    <div className="st-segmented" role="radiogroup">
      {options.map((o) => (
        <button
          key={o.value}
          role="radio"
          aria-checked={o.value === value}
          disabled={o.disabled}
          title={o.title}
          onClick={() => onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function Toggle({ checked, onChange, disabled }: { checked: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <button
      className="st-toggle"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
    >
      <span />
    </button>
  );
}

type RangeProps = { value: number; min: number; max: number; step: number; format: (v: number) => string; onChange: (v: number) => void };

export function Range({ value, min, max, step, format, onChange }: RangeProps) {
  const pct = ((value - min) / (max - min)) * 100;
  return (
    <div className="st-range">
      <input
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        style={{ "--pct": `${pct}%` } as React.CSSProperties}
        onChange={(e) => onChange(Number(e.target.value))}
      />
      <output>{format(value)}</output>
    </div>
  );
}

export function Note({ children }: { children: ReactNode }) {
  return <p className="st-note">{children}</p>;
}

type ChipsProps = { options: { value: string; label: string }[]; selected: string[]; max: number; onChange: (v: string[]) => void };

/** Seleção múltipla ordenada pela ordem de escolha; passa do `max`, o resto fica desabilitado. */
export function Chips({ options, selected, max, onChange }: ChipsProps) {
  return (
    <div className="st-chips">
      {options.map((o) => {
        const on = selected.includes(o.value);
        return (
          <button
            key={o.value}
            className="st-chip"
            aria-pressed={on}
            disabled={!on && selected.length >= max}
            onClick={() => onChange(on ? selected.filter((v) => v !== o.value) : [...selected, o.value])}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

/** Duração em minutos digitada ("25", "90m", "1h30", "1:30"), de 1 min a 24 h. Inválido volta pro valor anterior. */
export function DurationField({ value, onChange }: { value: number; onChange: (minutes: number) => void }) {
  const [text, setText] = useState<string | null>(null);
  const commit = () => {
    const parsed = text === null ? null : parseDuration(text);
    if (parsed !== null && parsed !== value) onChange(parsed);
    setText(null);
  };
  return (
    <input
      className="st-input"
      value={text ?? formatDuration(value)}
      size={7}
      aria-label="Duração, de 1 minuto a 24 horas"
      title="1 min a 24 h: 25, 90m, 1h30"
      onFocus={(e) => {
        setText(String(value));
        e.currentTarget.select();
      }}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === "Enter") e.currentTarget.blur();
        if (e.key === "Escape") {
          setText(null);
          e.currentTarget.blur();
        }
      }}
    />
  );
}

type SelectOption = { value: string; label: string; separator?: boolean };

const UpDown = () => (
  <svg width="10" height="14" viewBox="0 0 10 14" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="m2 5 3-3 3 3M2 9l3 3 3-3" />
  </svg>
);

/**
 * Menu de escolha no mesmo padrão do macOS (botão com setas, lista com ✓ no item atual) e acabamento do shadcn.
 * A lista é fixa na tela e sai do contêiner com rolagem, por isso vai pro `body`.
 */
export function Select({ value, options, onChange }: { value: string; options: SelectOption[]; onChange: (v: string) => void }) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [rect, setRect] = useState<DOMRect | null>(null);
  const choices = options.filter((o) => !o.separator);
  const [active, setActive] = useState(0);
  const open = rect !== null;
  const current = options.find((o) => o.value === value);

  const show = () => {
    setActive(Math.max(0, choices.findIndex((o) => o.value === value)));
    setRect(trigger.current!.getBoundingClientRect());
  };
  const close = () => setRect(null);
  const pick = (v: string) => {
    onChange(v);
    close();
    trigger.current?.focus();
  };

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (!(e.target as Element).closest(".st-menu, .st-select-trigger")) close();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
      else if (e.key === "ArrowDown") setActive((i) => Math.min(i + 1, choices.length - 1));
      else if (e.key === "ArrowUp") setActive((i) => Math.max(i - 1, 0));
      else if (e.key === "Enter") pick(choices[active].value);
      else return;
      e.preventDefault();
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    window.addEventListener("blur", close);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
      window.removeEventListener("blur", close);
      window.removeEventListener("resize", close);
    };
  });

  const below = rect ? window.innerHeight - rect.bottom : 0;
  const style = rect && {
    minWidth: rect.width,
    right: window.innerWidth - rect.right,
    ...(below > 220 || below > rect.top ? { top: rect.bottom + 4 } : { bottom: window.innerHeight - rect.top + 4 }),
  };

  return (
    <>
      <button ref={trigger} className="st-select-trigger" aria-haspopup="listbox" aria-expanded={open} onClick={() => (open ? close() : show())}>
        <span>{current?.label ?? value}</span>
        <UpDown />
      </button>
      {open &&
        createPortal(
          <ul className="st-menu" role="listbox" style={style!}>
            {options.map((o, i) =>
              o.separator ? (
                <li key={`sep${i}`} className="st-menu-sep" role="separator" />
              ) : (
                <li
                  key={o.value}
                  role="option"
                  aria-selected={o.value === value}
                  data-active={choices[active]?.value === o.value}
                  onMouseEnter={() => setActive(choices.findIndex((c) => c.value === o.value))}
                  onClick={() => pick(o.value)}
                >
                  <span className="st-menu-check">{o.value === value ? "✓" : ""}</span>
                  {o.label}
                </li>
              ),
            )}
          </ul>,
          document.body,
        )}
    </>
  );
}
