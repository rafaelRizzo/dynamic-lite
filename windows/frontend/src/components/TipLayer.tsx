import { motion, useReducedMotion } from "motion/react";
import { type CSSProperties, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

/** Espera antes da primeira dica; depois de uma aberta, as vizinhas aparecem na hora. */
const DELAY_MS = 30;
const GRACE_MS = 500;
/** Folga pra fechar: atravessar o vão até o botão vizinho desliza a dica em vez de piscar. */
const CLOSE_MS = 50;
/** Distância do alvo e folga mínima da borda da janela. */
const GAP = 8;
const MARGIN = 6;

const OPEN = { type: "spring", stiffness: 1100, damping: 48, opacity: { duration: 0.07 } } as const;
const CLOSE = { duration: 0.14, ease: "easeOut" } as const;

type Side = "top" | "bottom";
type Target = { el: HTMLElement; text: string; img?: string };
type Pos = { left: number; top: number; side: Side; arrow: number; glide: boolean };

/** Texto da dica de um elemento; `data-tip-overflow` só mostra quando o texto está cortado (reticências). */
function textOf(el: HTMLElement): string {
  if (el.dataset.tipOverflow !== undefined && el.scrollWidth <= el.clientWidth) return "";
  return el.dataset.tip ?? "";
}

/**
 * Dica de ferramenta da Island, no lugar do `title` nativo (lento, com cara de sistema e fora do tema).
 * Uma camada só, por delegação: qualquer elemento com `data-tip="texto"` ganha dica; `data-tip-side="bottom"`
 * abre embaixo (padrão: em cima) e `data-tip-img="url"` mostra uma imagem acima do texto. Fica sempre dentro da janela, com flip e clamp nas bordas.
 */
export function TipLayer() {
  const [target, setTarget] = useState<Target | null>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<Pos | null>(null);
  const ref = useRef<HTMLDivElement>(null);
  const reduced = useReducedMotion();
  const openRef = useRef(false);
  openRef.current = open;
  /** `open` do commit anterior: no commit que troca o alvo, diz se a dica já estava aberta */
  const wasOpen = useRef(false);

  useEffect(() => {
    let current: HTMLElement | null = null;
    let timer = 0;
    let lastHide = 0;

    const hide = () => {
      clearTimeout(timer);
      current = null;
      if (openRef.current) lastHide = Date.now();
      setOpen(false);
    };
    const show = (el: HTMLElement) => {
      const text = textOf(el);
      if (!text) return;
      setTarget({ el, text, img: el.dataset.tipImg });
      setOpen(true);
    };
    const onOver = (e: PointerEvent) => {
      const el = e.target instanceof Element ? e.target.closest<HTMLElement>("[data-tip]") : null;
      if (el === current) return;
      clearTimeout(timer);
      current = el;
      if (!el) {
        timer = window.setTimeout(hide, CLOSE_MS);
        return;
      }
      if (openRef.current) return show(el);
      timer = window.setTimeout(() => show(el), Date.now() - lastHide < GRACE_MS ? 0 : DELAY_MS);
    };
    // o mouse saiu da janela
    const onOut = (e: PointerEvent) => {
      if (!e.relatedTarget) hide();
    };

    document.addEventListener("pointerover", onOver);
    document.addEventListener("pointerout", onOut);
    document.addEventListener("pointerdown", hide, true);
    window.addEventListener("blur", hide);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("pointerover", onOver);
      document.removeEventListener("pointerout", onOut);
      document.removeEventListener("pointerdown", hide, true);
      window.removeEventListener("blur", hide);
    };
  }, []);

  // enquanto aberta: acompanha troca de texto (toggles) e some se o alvo saiu do DOM (troca de aba)
  useEffect(() => {
    if (!open || !target) return;
    const { el } = target;
    const sync = () => {
      const text = textOf(el);
      if (!el.isConnected || !text) setOpen(false);
      else setTarget((t) => (t && t.el === el && t.text !== text ? { ...t, text } : t));
    };
    const observer = new MutationObserver(sync);
    observer.observe(el, { attributes: true, attributeFilter: ["data-tip"] });
    const alive = window.setInterval(sync, 250);
    return () => {
      observer.disconnect();
      clearInterval(alive);
    };
  }, [open, target]);

  // mede a dica já renderizada e posiciona antes do paint
  useLayoutEffect(() => {
    const tip = ref.current;
    if (!target || !tip) return;
    // Island abaixo de 100% (App.tsx): o rect e a janela vêm em px já reduzidos, e left/top são reduzidos de novo pelo zoom
    const zoom = target.el.currentCSSZoom ?? 1;
    const rect = target.el.getBoundingClientRect();
    const r = { left: rect.left / zoom, top: rect.top / zoom, bottom: rect.bottom / zoom, width: rect.width / zoom };
    const viewW = innerWidth / zoom;
    const viewH = innerHeight / zoom;
    // offset*: ignora o scale da animação de entrada
    const { offsetWidth: width, offsetHeight: height } = tip;
    const prefer: Side = target.el.dataset.tipSide === "bottom" ? "bottom" : "top";
    const fits = (s: Side) => (s === "top" ? r.top - GAP - height >= MARGIN : r.bottom + GAP + height <= viewH - MARGIN);
    const side: Side = fits(prefer) ? prefer : fits(prefer === "top" ? "bottom" : "top") ? (prefer === "top" ? "bottom" : "top") : prefer;
    const left = Math.min(Math.max(r.left + r.width / 2 - width / 2, MARGIN), Math.max(MARGIN, viewW - width - MARGIN));
    const top = side === "top" ? Math.max(MARGIN, r.top - GAP - height) : Math.min(r.bottom + GAP, viewH - height - MARGIN);
    // glide: já estava aberta e só trocou de alvo, então desliza em vez de teleportar
    // a seta aponta pro centro do alvo mesmo com a dica empurrada pela borda
    const arrow = Math.min(Math.max(r.left + r.width / 2 - left, 10), width - 10);
    setPos({ left, top, side, arrow, glide: wasOpen.current });
  }, [target]);
  useLayoutEffect(() => {
    wasOpen.current = open;
  }, [open]);

  const shown = open && pos !== null;
  const side = pos?.side ?? "top";
  // fechada, a dica recua na direção do alvo
  const away = reduced ? 0 : side === "top" ? 6 : -6;

  return createPortal(
    <motion.div
      ref={ref}
      className="tip"
      role="tooltip"
      data-side={side}
      data-img={target?.img ? "" : undefined}
      data-glide={pos?.glide ?? false}
      style={{ left: pos?.left ?? 0, top: pos?.top ?? 0, "--arrow-x": `${pos?.arrow ?? 0}px`, originX: "var(--arrow-x)", originY: side === "top" ? 1 : 0 } as CSSProperties}
      initial={false}
      animate={shown ? { opacity: 1, scale: 1, y: 0 } : { opacity: 0, scale: reduced ? 1 : 0.85, y: away }}
      transition={shown ? OPEN : CLOSE}
    >
      {target?.img && <img src={target.img} alt="" />}
      {target?.text}
    </motion.div>,
    document.body,
  );
}
