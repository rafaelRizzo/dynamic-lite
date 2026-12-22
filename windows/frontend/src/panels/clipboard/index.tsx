import { AnimatePresence, motion } from "motion/react";
import { useEffect, useState } from "react";
import type { Panel } from "../../activities/types";
import { native, subscribe, type ClipItem, type Settings } from "../../lib/native";
import { CloseIcon, PasteImageIcon } from "../files/Effects";
import { ClipboardIcon } from "../icons";

const LIST = { width: 400, height: 196 };
/** prévia da imagem: ocupa quase toda a janela (windowHeight em layout.go) */
const PREVIEW = { width: 640, height: 430 };
/** o mesmo clipboardMax do Go */
const MAX = 10;

const CopyIcon = () => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="9" y="9" width="11" height="11" rx="2.5" />
    <path d="M5 15a2 2 0 0 1-1-1.7V6.5A2.5 2.5 0 0 1 6.5 4h6.8A2 2 0 0 1 15 5" />
  </svg>
);

type CardProps = { item: ClipItem; copied: boolean; onCopy: () => void; onPreview: () => void; onDelete: () => void };

/** Clique no texto copia; clique na imagem amplia (copiar fica no botão do canto). */
function Card({ item, copied, onCopy, onPreview, onDelete }: CardProps) {
  return (
    <motion.li
      layout="position"
      className="cb-card"
      initial={{ opacity: 0, y: 6 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, scale: 0.96 }}
      transition={{ duration: 0.18 }}
    >
      {item.image ? (
        <button className="cb-main" data-image onClick={onPreview} data-tip="Clique para ampliar" data-tip-img={item.image} data-tip-side="bottom" aria-label="Ampliar imagem">
          <img src={item.image} alt="" draggable={false} />
        </button>
      ) : (
        <button className="cb-main" onClick={onCopy} data-tip="Clique para copiar" aria-label={`Copiar: ${item.text.trim().slice(0, 80)}`}>
          <span className="cb-text">{item.text.trim()}</span>
        </button>
      )}
      <div className="cb-acts">
        {item.image && (
          <button className="cb-act" onClick={onCopy} data-tip="Copiar" aria-label="Copiar imagem">
            <CopyIcon />
          </button>
        )}
        <button className="cb-act" data-danger onClick={onDelete} data-tip="Apagar" aria-label="Apagar do histórico">
          <CloseIcon />
        </button>
      </div>
      {copied && <span className="cb-done" role="status">Copiado</span>}
    </motion.li>
  );
}

type ConfirmProps = { title: string; onConfirm: () => void; onCancel: () => void };

function ConfirmDelete({ title, onConfirm, onCancel }: ConfirmProps) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onCancel();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onCancel]);

  return (
    <motion.div className="cb-confirm" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.14 }}>
      <div className="cb-dialog" role="alertdialog" aria-modal="true" aria-labelledby="cb-confirm-title" aria-describedby="cb-confirm-sub">
        <div id="cb-confirm-title" className="cb-dialog-title">{title}</div>
        <div id="cb-confirm-sub" className="cb-dialog-sub">Não dá para desfazer.</div>
        <div className="cb-dialog-acts">
          <button className="cb-btn" autoFocus onClick={onCancel}>Cancelar</button>
          <button className="cb-btn" data-danger onClick={onConfirm}>Apagar</button>
        </div>
      </div>
    </motion.div>
  );
}

type PreviewProps = { item: ClipItem; copied: boolean; onCopy: () => void; onClose: () => void };

function Preview({ item, copied, onCopy, onClose }: PreviewProps) {
  const [full, setFull] = useState("");
  useEffect(() => {
    let alive = true;
    native.clipboardImage(item.id).then((src) => alive && setFull(src));
    return () => {
      alive = false;
    };
  }, [item.id]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <>
      <div className="fx-head cb-preview-head">
        <button className="fx-link" onClick={onClose}>Voltar</button>
        <button className="fx-link" onClick={onCopy}>{copied ? "Copiado" : "Copiar"}</button>
      </div>
      {/* a miniatura segura o lugar enquanto a imagem completa chega */}
      <img className="cb-preview" src={full || item.image} data-loading={!full || undefined} alt="Imagem copiada" draggable={false} />
    </>
  );
}

type ExpandedProps = { topInset: number; preview: ClipItem | null; setPreview: (item: ClipItem | null) => void };

function Expanded({ topInset, preview, setPreview }: ExpandedProps) {
  const [items, setItems] = useState<ClipItem[]>([]);
  const [copied, setCopied] = useState<number | null>(null);
  // o que espera confirmação para ser apagado: um item (id) ou todos
  const [deleting, setDeleting] = useState<number | "all" | null>(null);

  useEffect(() => {
    native.clipboardList().then((list) => setItems(list ?? []));
    return subscribe(native.onClipboard((list) => setItems(list ?? [])));
  }, []);

  // a ilha fechou ou trocou de aba: a próxima abertura começa na lista
  useEffect(() => () => setPreview(null), [setPreview]);

  useEffect(() => {
    if (copied === null) return;
    const timer = setTimeout(() => setCopied(null), 1200);
    return () => clearTimeout(timer);
  }, [copied]);

  const copy = (id: number) => {
    native.clipboardCopy(id);
    setCopied(id);
  };
  const confirmDelete = () => {
    if (deleting === "all") native.clipboardClear();
    else if (deleting !== null) native.clipboardRemove(deleting);
    setDeleting(null);
  };

  return (
    <div className="fx-expanded cb-expanded" style={{ paddingTop: topInset }}>
      {preview ? (
        <Preview item={preview} copied={copied === preview.id} onCopy={() => copy(preview.id)} onClose={() => setPreview(null)} />
      ) : items.length === 0 ? (
        <div className="fx-zone">
          <PasteImageIcon />
          <div className="fx-zone-title">Nada copiado ainda</div>
          <div className="fx-zone-sub">Copie um texto ou imagem e ele aparece aqui</div>
        </div>
      ) : (
        <>
          <div className="fx-head" inert={deleting !== null}>
            <span data-tip={`Guarda os últimos ${MAX}: o mais antigo sai quando entra um novo`}>{items.length} de {MAX}</span>
            <button className="fx-link" onClick={() => setDeleting("all")}>Limpar</button>
          </div>
          <ul className="fx-list cb-grid" inert={deleting !== null}>
            <AnimatePresence initial={false}>
              {items.map((it) => (
                <Card key={it.id} item={it} copied={copied === it.id} onCopy={() => copy(it.id)} onPreview={() => setPreview(it)} onDelete={() => setDeleting(it.id)} />
              ))}
            </AnimatePresence>
          </ul>
        </>
      )}
      <AnimatePresence>
        {deleting !== null && (
          <ConfirmDelete
            title={deleting === "all" ? "Apagar todo o histórico?" : "Apagar este item?"}
            onConfirm={confirmDelete}
            onCancel={() => setDeleting(null)}
          />
        )}
      </AnimatePresence>
    </div>
  );
}

/** Últimos textos e imagens copiados. Só na memória; senhas de gerenciadores são ignoradas. */
export function useClipboardPanel(settings: Settings): Panel | null {
  // fica aqui, e não no Expanded: a ilha cresce enquanto a prévia está aberta
  const [preview, setPreview] = useState<ClipItem | null>(null);
  if (!settings.showClipboard) return null;
  return {
    id: "clipboard",
    label: "Área de transferência",
    icon: <ClipboardIcon />,
    expanded: ({ topInset }) => <Expanded topInset={topInset} preview={preview} setPreview={setPreview} />,
    expandedSize: preview ? PREVIEW : LIST,
    solo: preview !== null,
  };
}
