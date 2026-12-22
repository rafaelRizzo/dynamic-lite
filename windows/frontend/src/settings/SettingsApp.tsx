import { useEffect, useState, type ReactNode } from "react";
import { useSettings } from "../hooks/useSettings";
import { useUpdate } from "../hooks/useUpdate";
import { native, type Place, type Settings, type Style } from "../lib/native";
import { BluetoothIcon, CalendarIcon, ClaudeIcon, ClipboardIcon, FolderIcon, GridIcon, MusicIcon, TimerIcon, WeatherIcon } from "../panels/icons";
import { SHORTCUTS } from "../panels/shortcuts/catalog";
import { Chips, DurationField, FeatureCard, Note, Range, Row, Section, Segmented, Select, Toggle } from "./controls";
import { EqualizerGifRows } from "./EqualizerGifRows";
import { AppearanceIcon, BehaviorIcon, GeneralIcon, TabsIcon } from "./navIcons";
import icon from "../assets/icon.png";
import "./settings.css";

type Update = (patch: Partial<Settings>) => void;

function useSounds() {
  const [sounds, setSounds] = useState<string[]>([]);
  useEffect(() => {
    native.listSounds().then(setSounds);
  }, []);
  return sounds;
}

function useDisplays() {
  const [displays, setDisplays] = useState<string[]>([]);
  useEffect(() => {
    const load = () => native.listDisplays().then(setDisplays);
    load();
    // monitor conectado com a janela aberta
    window.addEventListener("focus", load);
    return () => window.removeEventListener("focus", load);
  }, []);
  return displays;
}

/* ---------- Geral ---------- */

function UpdatesSection({ update, autoUpdate, onAutoUpdate }: { update: ReturnType<typeof useUpdate>; autoUpdate: boolean; onAutoUpdate: (v: boolean) => void }) {
  const { info, setInfo, installing, error, install } = update;
  const [checking, setChecking] = useState(false);
  const [checked, setChecked] = useState(false);
  const [checkError, setCheckError] = useState<string | null>(null);

  const check = () => {
    setChecking(true);
    setCheckError(null);
    native
      .checkUpdate()
      .then((found) => {
        setInfo(found);
        setChecked(true);
      })
      .catch((e) => setCheckError(String(e)))
      .finally(() => setChecking(false));
  };

  const status = error
    ? `Falhou: ${error}`
    : checkError
      ? `Não deu pra verificar: ${checkError}`
      : installing
        ? "Instalando, o app vai reabrir…"
        : info
          ? `Versão ${info.version} disponível (atual: ${info.currentVersion})`
          : checked
            ? "Você está na versão mais recente"
            : undefined;

  return (
    <Section title="Atualizações">
      <Row label="Verificar sozinho" hint="Ao abrir o app e uma vez por dia">
        <Toggle checked={autoUpdate} onChange={onAutoUpdate} />
      </Row>
      <Row label={info ? "Atualização disponível" : "Procurar atualização"} hint={status}>
        {info ? (
          <button className="st-button st-button-primary" onClick={install} disabled={installing}>
            {installing ? "Instalando…" : "Instalar e reabrir"}
          </button>
        ) : (
          <button className="st-button" onClick={check} disabled={checking}>
            {checking ? "Verificando…" : "Verificar agora"}
          </button>
        )}
      </Row>
    </Section>
  );
}

function GeneralPage({ settings, update, appUpdate }: { settings: Settings; update: Update; appUpdate: ReturnType<typeof useUpdate> }) {
  const displays = useDisplays();
  const [autostart, setAutostart] = useState<boolean | null>(null);
  useEffect(() => {
    native.getAutostart().then(setAutostart);
  }, []);
  const missingDisplay = !["auto", "main", ...displays].includes(settings.display);

  return (
    <>
      <Section title="Tela">
        <Row label="Mostrar em">
          <Select
            value={settings.display}
            onChange={(display) => update({ display })}
            options={[
              { value: "auto", label: "Automática (principal)" },
              ...(displays.length > 0 ? [{ value: "", label: "", separator: true }] : []),
              ...displays.map((name) => ({ value: name, label: name })),
              ...(missingDisplay ? [{ value: settings.display, label: `${settings.display} (desconectada)` }] : []),
            ]}
          />
        </Row>
        <Row label="Esconder sem música" hint="Esconde a barrinha quando nada está tocando">
          <Toggle checked={settings.hideIdleWithoutNotch} onChange={(hideIdleWithoutNotch) => update({ hideIdleWithoutNotch })} />
        </Row>
      </Section>

      <Section title="Sistema">
        <Row label="Iniciar com o Windows">
          <Toggle checked={autostart ?? false} disabled={autostart === null} onChange={(enabled) => native.setAutostart(enabled).then(setAutostart)} />
        </Row>
        <Row label="Ícone na bandeja" hint="Sem ele, use o clique direito na Island">
          <Toggle checked={settings.showMenuBarIcon} onChange={(showMenuBarIcon) => update({ showMenuBarIcon })} />
        </Row>
      </Section>

      <UpdatesSection update={appUpdate} autoUpdate={settings.autoUpdate} onAutoUpdate={(autoUpdate) => update({ autoUpdate })} />
    </>
  );
}

/* ---------- Aparência ---------- */

const STYLES: { value: Style; label: string; hint: string }[] = [
  { value: "black", label: "Preto", hint: "Fundo preto" },
  { value: "translucent", label: "Translúcido", hint: "Vê o que está atrás" },
  { value: "themed", label: "Capa", hint: "Na cor da capa da música" },
];

function StyleTiles({ value, onChange }: { value: Style; onChange: (s: Style) => void }) {
  return (
    <div className="st-tiles" role="radiogroup" aria-label="Estilo do painel aberto">
      {STYLES.map((s) => (
        <button key={s.value} className="st-tile" role="radio" aria-checked={value === s.value} title={s.hint} onClick={() => onChange(s.value)}>
          <span className="st-tile-preview" data-style={s.value}>
            <i />
          </span>
          <span className="st-tile-label">{s.label}</span>
        </button>
      ))}
    </div>
  );
}

function AppearancePage({ settings, update }: { settings: Settings; update: Update }) {
  return (
    <>
      <Section title="Estilo do painel aberto">
        <div className="st-tiles-wrap">
          <StyleTiles value={settings.style} onChange={(style) => update({ style })} />
        </div>
        {settings.style === "translucent" && (
          <Row label="Opacidade">
            <Range value={Math.round(settings.opacity * 100)} min={60} max={100} step={5} format={(v) => `${v}%`} onChange={(v) => update({ opacity: v / 100 })} />
          </Row>
        )}
        <Row label="Tamanho da Island" hint="Aumenta ou diminui a Island inteira">
          <Range value={Math.round(settings.islandScale * 100)} min={70} max={160} step={5} format={(v) => `${v}%`} onChange={(v) => update({ islandScale: v / 100 })} />
        </Row>
        {settings.style === "themed" ? (
          <Note>A Island compacta e a aberta seguem a cor da capa. O texto e os controles ficam claros ou escuros pra manter a leitura.</Note>
        ) : (
          <Row label="Cor de destaque" hint="Progresso e equalizer. A Island compacta é sempre preta">
            <Segmented
              value={settings.accent}
              onChange={(accent) => update({ accent })}
              options={[
                { value: "artwork", label: "Da capa" },
                { value: "white", label: "Branca" },
              ]}
            />
          </Row>
        )}
      </Section>

      <Section title="Equalizer">
        <EqualizerGifRows settings={settings} update={update} />
      </Section>
    </>
  );
}

/* ---------- Comportamento ---------- */

function BehaviorPage({ settings, update }: { settings: Settings; update: Update }) {
  return (
    <>
      <Section title="Abrir e fechar">
        <Row label="Abrir com">
          <Segmented
            value={settings.expandOn}
            onChange={(expandOn) => update({ expandOn })}
            options={[
              { value: "hover", label: "Passar o mouse" },
              { value: "click", label: "Clique" },
            ]}
          />
        </Row>
        {settings.expandOn === "hover" && (
          <Row label="Espera pra abrir">
            <Range value={settings.hoverDelayMs} min={0} max={600} step={20} format={(v) => `${v} ms`} onChange={(hoverDelayMs) => update({ hoverDelayMs })} />
          </Row>
        )}
        <Row label="Espera pra fechar" hint="Quanto a Island espera depois que o mouse sai. Se o mouse voltar nesse tempo, ela não fecha">
          <Range value={settings.hoverExitDelayMs} min={0} max={2000} step={50} format={(v) => `${v} ms`} onChange={(hoverExitDelayMs) => update({ hoverExitDelayMs })} />
        </Row>
      </Section>

      <Section title="Detalhes">
        <Row label="Gesto de 2 dedos" hint="Com a Island aberta e o mouse nela, deslize 2 dedos pro lado no touchpad (ou use Shift + roda do mouse) pra trocar de aba">
          <Toggle checked={settings.swipeTabs} onChange={(swipeTabs) => update({ swipeTabs })} />
        </Row>
        {settings.swipeTabs && (
          <Row label="Inverter a direção do gesto">
            <Toggle checked={settings.invertSwipe} onChange={(invertSwipe) => update({ invertSwipe })} />
          </Row>
        )}
        <Row label="Lembrar a última aba" hint="Reabre na aba em que parou, mesmo depois de reiniciar o app. Desligado, sempre abre na primeira">
          <Toggle checked={settings.rememberTab} onChange={(rememberTab) => update({ rememberTab })} />
        </Row>
      </Section>
    </>
  );
}

/* ---------- Abas ---------- */

/** Busca cidades enquanto digita e mostra a lista logo abaixo; só grava ao escolher uma. */
function CityField({ value, onPick }: { value: string; onPick: (p: Place) => void }) {
  const [text, setText] = useState(value);
  const [places, setPlaces] = useState<Place[]>([]);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open || text.trim().length < 2) return setPlaces([]);
    const id = setTimeout(() => native.weatherSearch(text).then(setPlaces).catch(() => setPlaces([])), 300);
    return () => clearTimeout(id);
  }, [text, open]);

  return (
    <div className="st-city">
      <input
        className="st-input st-input-wide"
        value={text}
        maxLength={80}
        placeholder="Buscar cidade"
        onFocus={(e) => {
          e.currentTarget.select();
          setOpen(true);
        }}
        onChange={(e) => {
          setText(e.target.value);
          setOpen(true);
        }}
        onBlur={() => setTimeout(() => (setOpen(false), setText(value)), 150)}
      />
      {open && places.length > 0 && (
        <ul className="st-suggest">
          {places.map((p) => (
            <li key={`${p.lat},${p.lon}`}>
              <button
                className="st-suggest-item"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  onPick(p);
                  setText(p.label);
                  setOpen(false);
                }}
              >
                {p.label}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function TabsPage({ settings, update }: { settings: Settings; update: Update }) {
  const sounds = useSounds();
  return (
    <>
      <p className="st-intro">Escolha quais abas aparecem na Island aberta. As opções de cada uma ficam dentro do cartão quando ela está ligada.</p>

      <FeatureCard icon={<MusicIcon />} title="Música" description="Spotify, letra e áudio de outros apps">
        <Note>O controle de volume da Island mexe no volume do Spotify no Mixer de volume do Windows (Configurações → Som → Mixer), e não no slider de dentro do Spotify. Os dois se multiplicam, então não ficam iguais.</Note>
        <Row label="Letra" hint="Botão de letra sincronizada no player">
          <Toggle checked={settings.showLyrics} onChange={(showLyrics) => update({ showLyrics })} />
        </Row>
        {settings.showLyrics && (
          <>
            <Row label="Ajuste da letra" hint="Se a letra chega tarde, aumente; se chega cedo, diminua">
              <Range
                value={Math.round(settings.lyricsOffsetMs / 100)}
                min={-30}
                max={30}
                step={1}
                format={(v) => `${v > 0 ? "+" : ""}${(v / 10).toFixed(1)} s`}
                onChange={(v) => update({ lyricsOffsetMs: v * 100 })}
              />
            </Row>
            <Note>A letra vem do LRCLIB (lrclib.net). Ao abrir o painel de letra, o título, o artista e o álbum da faixa vão pra esse serviço. Nem toda música tem letra.</Note>
          </>
        )}
        <Row label="Seguir o áudio do sistema" hint="YouTube, Apple Music e outros apps, quando o Spotify está parado">
          <Toggle checked={settings.systemAudio} onChange={(systemAudio) => update({ systemAudio })} />
        </Row>
        {settings.systemAudio && (
          <Note>O Windows não pede permissão nem mostra indicador: a captura é só do que sai pela caixa de som padrão.</Note>
        )}
      </FeatureCard>

      <FeatureCard
        icon={<CalendarIcon />}
        title="Agenda"
        description="Lembretes com hora (o Calendário do Windows não é lido)"
        checked={settings.showAgenda}
        onChange={(showAgenda) => update({ showAgenda })}
      >
        <Note>Dica: nos lembretes, escreva "todo dia 9h academia", "dias úteis 8h standup" ou "toda sexta 17h feira" pra repetir.</Note>
      </FeatureCard>

      <FeatureCard
        icon={<TimerIcon />}
        title="Pomodoro"
        description="Foco e pausas. Com o timer rodando, o tempo aparece na Island fechada"
        checked={settings.showPomodoro}
        onChange={(showPomodoro) => update({ showPomodoro })}
      >
        <Row label="Foco" hint="De 1 minuto a 24 horas: 25, 90m, 1h30">
          <DurationField value={settings.focusMin} onChange={(focusMin) => update({ focusMin })} />
        </Row>
        <Row label="Pausa curta">
          <DurationField value={settings.shortBreakMin} onChange={(shortBreakMin) => update({ shortBreakMin })} />
        </Row>
        <Row label="Pausa longa">
          <DurationField value={settings.longBreakMin} onChange={(longBreakMin) => update({ longBreakMin })} />
        </Row>
        <Row label="Pausa longa a cada">
          <Range value={settings.longEvery} min={2} max={8} step={1} format={(v) => `${v} focos`} onChange={(longEvery) => update({ longEvery })} />
        </Row>
        <Row label="Começar a próxima fase sozinho" hint="Sem isso, o aviso pergunta se você quer iniciar">
          <Toggle checked={settings.autoStartNext} onChange={(autoStartNext) => update({ autoStartNext })} />
        </Row>
        <Row label="Som dos avisos" hint="Também toca nos lembretes">
          <div className="st-inline">
            <Select
              value={settings.sfx}
              onChange={(sfx) => update({ sfx })}
              options={[...(sounds.includes(settings.sfx) ? [] : [settings.sfx]), ...sounds].map((name) => ({ value: name, label: name }))}
            />
            <button className="st-button" onClick={() => native.playSound(settings.sfx, settings.sfxVolume)}>Testar</button>
          </div>
        </Row>
        <Row label="Volume do som">
          <Range value={Math.round(settings.sfxVolume * 100)} min={10} max={100} step={5} format={(v) => `${v}%`} onChange={(v) => update({ sfxVolume: v / 100 })} />
        </Row>
      </FeatureCard>

      <FeatureCard
        icon={<ClaudeIcon />}
        title="Claude Code"
        description="Custo de hoje, sessão de 5h e limite semanal do plano"
        checked={settings.showClaudeUsage}
        onChange={(showClaudeUsage) => update({ showClaudeUsage })}
      >
        <Row label="Consultar o limite na conta" hint="Usa o token do Claude Code (~/.claude/.credentials.json) e pergunta à Anthropic (api.anthropic.com), como o /usage. O token só fica na memória">
          <Toggle checked={settings.claudeLiveLimits} onChange={(claudeLiveLimits) => update({ claudeLiveLimits })} />
        </Row>
        <Note>
          {settings.claudeLiveLimits
            ? "Se a consulta falhar, o app lê o arquivo ~/.claude/dynano-usage.json do statusline."
            : "Sem a consulta, o limite vem do statusline: grave o JSON recebido em ~/.claude/dynano-usage.json (cat > ~/.claude/dynano-usage.json). Só atualiza com o Claude Code no terminal."}
        </Note>
      </FeatureCard>

      <FeatureCard
        icon={<WeatherIcon />}
        title="Clima"
        description="Temperatura, chuva e próximas horas, pela Open-Meteo"
        defaultOpen={!settings.weatherCity}
        checked={settings.showWeather}
        onChange={(showWeather) => update({ showWeather })}
      >
        <Row label="Cidade" hint="Digite e escolha uma da lista. Só a posição da cidade vai pra internet">
          <CityField value={settings.weatherCity} onPick={(p) => update({ weatherCity: p.label, weatherLat: p.lat, weatherLon: p.lon })} />
        </Row>
      </FeatureCard>

      <FeatureCard
        icon={<ClipboardIcon />}
        title="Área de transferência"
        description="Os últimos 10 textos copiados. Ficam só na memória e somem ao fechar o app; senhas de gerenciadores são ignoradas"
        checked={settings.showClipboard}
        onChange={(showClipboard) => update({ showClipboard })}
      />

      <FeatureCard
        icon={<BluetoothIcon />}
        title="Bateria Bluetooth"
        description="Nível de fones, mouse e teclado conectados. Vermelho abaixo de 20%"
        checked={settings.showBluetooth}
        onChange={(showBluetooth) => update({ showBluetooth })}
      />

      <FeatureCard
        icon={<FolderIcon />}
        title="Arquivos"
        description="Prateleira pra guardar arquivos e prints, e conversor de áudio"
        checked={settings.showFiles}
        onChange={(showFiles) => update({ showFiles })}
      >
        <Row label="Som ao terminar a conversão" hint="Usa o mesmo som e volume do Pomodoro">
          <Toggle checked={settings.convertSound} onChange={(convertSound) => update({ convertSound })} />
        </Row>
        <Note>Os itens ficam numa pasta do app, sem limite de tamanho nem de tempo, até você remover. O conversor roda no seu computador: nenhum arquivo vai pra fora.</Note>
      </FeatureCard>

      <FeatureCard
        icon={<GridIcon />}
        title="Atalhos"
        description="Botões que abrem páginas das Configurações do Windows"
        checked={settings.showShortcuts}
        onChange={(showShortcuts) => update({ showShortcuts })}
      >
        <Chips options={SHORTCUTS.map((s) => ({ value: s.id, label: s.label }))} selected={settings.shortcuts} max={12} onChange={(shortcuts) => update({ shortcuts })} />
      </FeatureCard>
    </>
  );
}

/* ---------- Estrutura ---------- */

type PageId = "general" | "appearance" | "behavior" | "tabs";
const PAGES: { id: PageId; label: string; icon: ReactNode }[] = [
  { id: "general", label: "Geral", icon: <GeneralIcon /> },
  { id: "appearance", label: "Aparência", icon: <AppearanceIcon /> },
  { id: "behavior", label: "Comportamento", icon: <BehaviorIcon /> },
  { id: "tabs", label: "Abas", icon: <TabsIcon /> },
];

export function SettingsApp() {
  const { settings, update } = useSettings();
  const [page, setPage] = useState<PageId>("general");
  const [version, setVersion] = useState("");
  const appUpdate = useUpdate();
  const autoUpdate = settings?.autoUpdate;

  useEffect(() => {
    native.getVersion().then(setVersion);
  }, []);

  // abrir os Ajustes já checa, sem esperar a checagem diária
  useEffect(() => {
    if (autoUpdate) native.checkUpdate().catch(() => {});
  }, [autoUpdate]);

  if (!settings) return null;
  const current = PAGES.find((p) => p.id === page)!;

  return (
    <div className="st-shell">
      <aside className="st-sidebar">
        <div className="st-brand">
          <img className="st-logo" src={icon} alt="" />
          <div>
            <strong>Dynamic Lite</strong>
            <small>Versão {version}</small>
          </div>
        </div>
        <nav className="st-nav">
          {PAGES.map((p) => (
            <button key={p.id} className="st-nav-item" aria-current={p.id === page} onClick={() => setPage(p.id)}>
              {p.icon}
              {p.label}
            </button>
          ))}
        </nav>
        {appUpdate.info && (
          <button className="st-button st-button-primary st-sidebar-update" onClick={appUpdate.install} disabled={appUpdate.installing} title={`Instala a versão ${appUpdate.info.version} e reabre o app`}>
            {appUpdate.installing ? "Instalando…" : `Atualizar pra ${appUpdate.info.version}`}
          </button>
        )}
      </aside>

      <main className="st-content" key={page}>
        <h1>{current.label}</h1>
        {page === "general" && <GeneralPage settings={settings} update={update} appUpdate={appUpdate} />}
        {page === "appearance" && <AppearancePage settings={settings} update={update} />}
        {page === "behavior" && <BehaviorPage settings={settings} update={update} />}
        {page === "tabs" && <TabsPage settings={settings} update={update} />}
      </main>
    </div>
  );
}
