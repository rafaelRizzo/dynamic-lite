import { motion } from "motion/react";
import { useCallback, useEffect, useState } from "react";
import { native, subscribe, type Alert } from "../lib/native";
import { CalendarIcon, ChatIcon, TimerIcon } from "../panels/icons";
import type { Panel } from "./types";

const ALERT_MS = 8000;
const SIZE = { width: 340, height: 96 };
/** mensagem tem até 2 linhas de texto */
const MESSAGE_SIZE = { width: 340, height: 112 };
function Expanded({ alert, topInset, onDismiss }: { alert: Alert; topInset: number; onDismiss: () => void }) {
  const startNext = alert.kind === "pomodoro" && !alert.started;
  const reminderId = alert.kind === "reminder" ? alert.reminderId : null;
  const repeats = alert.repeats;
  return (
    <div className="al-expanded" style={{ paddingTop: topInset }}>
      <div className="al-head">
        <span className="al-badge">{alert.kind === "pomodoro" ? <TimerIcon /> : alert.kind === "message" ? <ChatIcon /> : <CalendarIcon />}</span>
        <div className="al-meta">
          <div className="al-title">{alert.title}</div>
          {alert.body && (
            <div className="al-body" data-clamp={alert.kind === "message" || undefined}>
              {alert.kind === "message" && `${alert.app}${(alert.count ?? 1) > 1 ? ` · ${alert.count} mensagens` : ""}: `}
              {alert.body}
            </div>
          )}
        </div>
      </div>
      <div className="al-actions">
        {reminderId !== null ? (
          <>
            <motion.button
              className="up-btn"
              onClick={() => {
                native.remindersSnooze(reminderId, 5);
                onDismiss();
              }}
              whileTap={{ scale: 0.94 }}
            >
              Adiar 5 min
            </motion.button>
            <motion.button
              className="up-btn up-btn-primary"
              onClick={() => {
                if (!repeats) native.remindersDone(reminderId);
                onDismiss();
              }}
              whileTap={{ scale: 0.94 }}
            >
              {repeats ? "Ok" : "Concluir"}
            </motion.button>
          </>
        ) : (
          <motion.button className="up-btn" onClick={onDismiss} whileTap={{ scale: 0.94 }}>
            {startNext ? "Depois" : "Ok"}
          </motion.button>
        )}
        {alert.kind === "message" && alert.app && (
          <motion.button
            className="up-btn up-btn-primary"
            onClick={() => {
              native.openMessageApp(alert.app!);
              onDismiss();
            }}
            whileTap={{ scale: 0.94 }}
          >
            Abrir
          </motion.button>
        )}
        {startNext && (
          <motion.button
            className="up-btn up-btn-primary"
            onClick={() => {
              native.pomodoroStart();
              onDismiss();
            }}
            whileTap={{ scale: 0.94 }}
          >
            Iniciar
          </motion.button>
        )}
      </div>
    </div>
  );
}

/**
 * Avisos disparados pelo Go. O primeiro da fila abre a Island sozinha (painel forçado, fora da barra de abas)
 * e some em alguns segundos; com o mouse em cima, fica.
 */
export function useAlertPanel(hovered: boolean): Panel | null {
  const [queue, setQueue] = useState<Alert[]>([]);
  useEffect(
    () =>
      subscribe(
        native.onAlert((a) =>
          setQueue((q) => {
            // rajada de mensagens do mesmo app vira um aviso só (o último texto, com a contagem)
            const i = a.kind === "message" ? q.findIndex((x) => x.kind === "message" && x.app === a.app) : -1;
            if (i < 0) return [...q, a];
            return q.map((x, j) => (j === i ? { ...a, count: (x.count ?? 1) + 1 } : x));
          }),
        ),
      ),
    [],
  );

  const current = queue[0];
  const dismiss = useCallback(() => setQueue((q) => q.slice(1)), []);
  useEffect(() => {
    if (!current || hovered) return;
    const id = setTimeout(dismiss, ALERT_MS);
    return () => clearTimeout(id);
  }, [current, hovered, dismiss]);

  if (!current) return null;
  return {
    id: "alert",
    label: current.title,
    icon: null,
    hidden: true,
    expanded: ({ topInset }) => <Expanded alert={current} topInset={topInset} onDismiss={dismiss} />,
    expandedSize: current.kind === "message" ? MESSAGE_SIZE : SIZE,
  };
}
