export type Repeat = "" | "daily" | "weekly" | "weekdays";
export type ParsedReminder = { at: number; text: string; repeat: Repeat };

/** "20m ligar", "em 2h revisar", "15:30 reunião", "9h30 dentista", "amanhã 9h pagar". Sem texto ou hora válida: null. */
const MINUTES = /^(?:(?:em|daqui)\s+)?(\d+)\s*(?:m|min|mins|minutos?)\s+(.+)$/i;
const HOURS = /^(?:em|daqui)\s+(\d+)\s*(?:h|hs|horas?)\s+(.+)$/i;
const CLOCK = /^(amanh[ãa]\s+)?(?:[àa]s\s+)?(\d{1,2})(?::(\d{2})|h(\d{2})?)\s+(.+)$/i;

const MINUTE = 60_000;

/**
 * `day` é o dia selecionado na Agenda: hora do relógio vale pra ele (e "amanhã" soma um dia).
 * Hoje, uma hora que já passou vai pro dia seguinte.
 */
export function parseReminder(input: string, now: Date, day: Date = now): ParsedReminder | null {
  const raw = input.trim().replace(/\s+/g, " ");

  const repeating = REPEAT.exec(raw);
  if (repeating) return parseRepeating(repeating, now);

  const minutes = MINUTES.exec(raw);
  if (minutes) return { at: now.getTime() + Number(minutes[1]) * MINUTE, text: minutes[2], repeat: "" };

  const hours = HOURS.exec(raw);
  if (hours) return { at: now.getTime() + Number(hours[1]) * 60 * MINUTE, text: hours[2], repeat: "" };

  const clock = CLOCK.exec(raw);
  if (!clock) return null;
  const hh = Number(clock[2]);
  const mm = Number(clock[3] ?? clock[4] ?? 0);
  if (hh > 23 || mm > 59) return null;
  const at = new Date(day.getFullYear(), day.getMonth(), day.getDate() + (clock[1] ? 1 : 0), hh, mm);
  const sameDayAsNow = at.toDateString() === now.toDateString();
  if (sameDayAsNow && at.getTime() <= now.getTime()) at.setDate(at.getDate() + 1);
  return { at: at.getTime(), text: clock[5], repeat: "" };
}

/** "todo dia 9h x", "dias úteis 8h x", "toda semana 10h x", "toda segunda 10h x". Só hora do relógio. */
const REPEAT = /^(todo dia|diariamente|dias [úu]teis|toda semana|semanalmente|toda (segunda|ter[çc]a|quarta|quinta|sexta|s[áa]bado)|todo domingo) (.+)$/i;
const WEEKDAYS = ["domingo", "segunda", "ter", "quarta", "quinta", "sexta", "s"];

function parseRepeating(match: RegExpExecArray, now: Date): ParsedReminder | null {
  const clock = CLOCK.exec(match[3]);
  if (!clock || clock[1]) return null;
  const hh = Number(clock[2]);
  const mm = Number(clock[3] ?? clock[4] ?? 0);
  if (hh > 23 || mm > 59) return null;

  const kind = match[1].toLowerCase();
  const named = match[2]?.toLowerCase() ?? (kind === "todo domingo" ? "domingo" : null);
  const weekday = named ? WEEKDAYS.findIndex((w) => named.startsWith(w)) : -1;
  const repeat: Repeat = /dias [úu]teis/.test(kind) ? "weekdays" : /todo dia|diariamente/.test(kind) ? "daily" : "weekly";

  const at = new Date(now.getFullYear(), now.getMonth(), now.getDate(), hh, mm);
  const wrong = () => (weekday >= 0 && at.getDay() !== weekday) || (repeat === "weekdays" && [0, 6].includes(at.getDay()));
  while (at.getTime() <= now.getTime() || wrong()) at.setDate(at.getDate() + 1);
  return { at: at.getTime(), text: clock[5], repeat };
}
