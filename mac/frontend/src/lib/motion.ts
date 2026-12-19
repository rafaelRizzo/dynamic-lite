import type { Transition } from "motion/react";

const SPRING: Transition = { type: "spring", stiffness: 500, damping: 32 };

/** Entrada em cascata dos itens de um painel: sobem um depois do outro (`i` = posição). */
export const rise = (i: number) => ({
  initial: { opacity: 0, y: 8 },
  animate: { opacity: 1, y: 0, transition: { ...SPRING, delay: 0.05 + i * 0.04 } },
});
