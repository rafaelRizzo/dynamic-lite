import { motion } from "motion/react";
import { useEffect, useState } from "react";
import type { Panel } from "../../activities/types";
import { rise } from "../../lib/motion";
import { native, subscribe, type ClipItem, type Settings } from "../../lib/native";
import { ClipboardIcon } from "../icons";

const WIDTH = 400;
const HEIGHT = 180;

/** Última cópia clicada: mostra o "Copiado" só na linha certa. */
function Expanded({ topInset }: { topInset: number }) {
  const [items, setItems] = useState<ClipItem[]>([]);
  const [copied, setCopied] = useState<number | null>(null);

  useEffect(() => {
    native.clipboardList().then((list) => setItems(list ?? []));
    return subscribe(native.onClipboard((list) => setItems(list ?? [])));
  }, []);

  const copy = (id: number) => {
    native.clipboardCopy(id);
    setCopied(id);
    setTimeout(() => setCopied(null), 1200);
  };

  return (
    <div className="cb-expanded" style={{ paddingTop: topInset }}>
      {items.length === 0 ? (
        <div className="cb-empty">Copie um texto ou imagem e ele aparece aqui</div>
      ) : (
        <>
          <ul className="cb-list">
            {items.map((it, i) => (
              <motion.li key={it.id} {...rise(i)}>
                <button className="cb-row" onClick={() => copy(it.id)} data-tip="Copiar de novo">
                  {it.image ? (
                    <>
                      <img className="cb-thumb" src={it.image} alt="" draggable={false} />
                      <span className="cb-text cb-dim">Imagem</span>
                    </>
                  ) : (
                    <span className="cb-text">{it.text.replace(/\s+/g, " ")}</span>
                  )}
                  {copied === it.id && <span className="cb-done">Copiado</span>}
                </button>
              </motion.li>
            ))}
          </ul>
          <button className="cb-clear" onClick={() => native.clipboardClear()}>Limpar</button>
        </>
      )}
    </div>
  );
}

/** Últimos textos e imagens copiados. Só na memória; senhas de gerenciadores são ignoradas. */
export function useClipboardPanel(settings: Settings): Panel | null {
  if (!settings.showClipboard) return null;
  return {
    id: "clipboard",
    label: "Área de transferência",
    icon: <ClipboardIcon />,
    expanded: ({ topInset }) => <Expanded topInset={topInset} />,
    expandedSize: { width: WIDTH, height: HEIGHT },
  };
}
