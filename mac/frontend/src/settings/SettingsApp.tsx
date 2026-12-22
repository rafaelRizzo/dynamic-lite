import { useEffect, useState, type ReactNode } from "react";
import { usePlatform, useSettings } from "../hooks/useSettings";
import { useUpdate } from "../hooks/useUpdate";
import { native, type NotificationsStatus, type Place, type Settings, type Style } from "../lib/native";
import { BluetoothIcon, CalendarIcon, ClaudeIcon, ClipboardIcon, FolderIcon, GridIcon, MusicIcon, TimerIcon, WeatherIcon } from "../panels/icons";
import { SHORTCUTS } from "../panels/shortcuts/catalog";
import { Chips, DurationField, FeatureCard, Note, Range, Row, Section, Segmented, Select, Toggle } from "./controls";
import { EqualizerGifRows } from "./EqualizerGifRows";
import { AppearanceIcon, BehaviorIcon, GeneralIcon, MessagesIcon, TabsIcon } from "./navIcons";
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
              { value: "auto", label: "Automática (tela com notch)" },
              { value: "main", label: "Principal (com a barra de menus)" },
              ...(displays.length > 0 ? [{ value: "", label: "", separator: true }] : []),
              ...displays.map((name) => ({ value: name, label: name })),
              ...(missingDisplay ? [{ value: settings.display, label: `${settings.display} (desconectada)` }] : []),
            ]}
          />
        </Row>
        <Row label="Mesas" hint="Só a atual: fica presa na mesa ativa ao escolher">
          <Segmented
            value={settings.allSpaces ? "all" : "current"}
            onChange={(v) => update({ allSpaces: v === "all" })}
            options={[
              { value: "all", label: "Todas" },
              { value: "current", label: "Só a atual" },
            ]}
          />
        </Row>
        <Row label="Esconder no Mission Control" hint="Não cobre a barra de mesas no topo">
          <Toggle checked={settings.hideInMissionControl} onChange={(hideInMissionControl) => update({ hideInMissionControl })} />
        </Row>
        <Row label="Esconder sem música" hint="Só em telas sem notch">
          <Toggle checked={settings.hideIdleWithoutNotch} onChange={(hideIdleWithoutNotch) => update({ hideIdleWithoutNotch })} />
        </Row>
      </Section>

      <Section title="Sistema">
        <Row label="Iniciar com o macOS">
          <Toggle checked={autostart ?? false} disabled={autostart === null} onChange={(enabled) => native.setAutostart(enabled).then(setAutostart)} />
        </Row>
        <Row label="Ícone na barra de menus" hint="Sem ele, use o clique direito na Island">
          <Toggle checked={settings.showMenuBarIcon} onChange={(showMenuBarIcon) => update({ showMenuBarIcon })} />
        </Row>
      </Section>

      <UpdatesSection update={appUpdate} autoUpdate={settings.autoUpdate} onAutoUpdate={(autoUpdate) => update({ autoUpdate })} />
    </>
  );
}

/* ---------- Aparência ---------- */

const STYLES: { value: Style; label: string; hint: string }[] = [
  { value: "black", label: "Preto", hint: "Fundo preto, funde com o notch" },
  { value: "translucent", label: "Translúcido", hint: "Vê o que está atrás" },
  { value: "glass", label: "Vidro", hint: "Liquid Glass, macOS 26 ou mais novo" },
  { value: "themed", label: "Capa", hint: "Na cor da capa da música" },
];

function StyleTiles({ value, glassSupported, onChange }: { value: Style; glassSupported: boolean; onChange: (s: Style) => void }) {
  return (
    <div className="st-tiles" role="radiogroup" aria-label="Estilo do painel aberto">
      {STYLES.map((s) => {
        const disabled = s.value === "glass" && !glassSupported;
        return (
          <button
            key={s.value}
            className="st-tile"
            role="radio"
            aria-checked={value === s.value}
            disabled={disabled}
            title={disabled ? "Requer macOS 26 ou mais novo" : s.hint}
            onClick={() => onChange(s.value)}
          >
            <span className="st-tile-preview" data-style={s.value}>
              <i />
            </span>
            <span className="st-tile-label">{s.label}</span>
          </button>
        );
      })}
    </div>
  );
}

function AppearancePage({ settings, update, glassSupported }: { settings: Settings; update: Update; glassSupported: boolean }) {
  const glassFallback = settings.style === "glass" && !glassSupported;
  return (
    <>
      <Section title="Estilo do painel aberto">
        <div className="st-tiles-wrap">
          <StyleTiles value={settings.style} glassSupported={glassSupported} onChange={(style) => update({ style })} />
        </div>
        {glassFallback && <Note>Liquid Glass requer macOS 26 ou mais novo. Usando Translúcido.</Note>}
        {(settings.style === "translucent" || glassFallback) && (
          <Row label="Opacidade">
            <Range value={Math.round(settings.opacity * 100)} min={60} max={100} step={5} format={(v) => `${v}%`} onChange={(v) => update({ opacity: v / 100 })} />
          </Row>
        )}
        {settings.style === "themed" ? (
          <Note>A Island compacta e a aberta seguem a cor da capa. O texto e os controles ficam claros ou escuros pra manter a leitura.</Note>
        ) : (
          <Row label="Cor de destaque" hint="Progresso e equalizer. No Vidro a Island compacta também vira vidro; nos outros estilos ela é preta, pra fundir com o notch">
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
        <Row label="Lembrar a última aba" hint="Reabre na aba em que parou, mesmo depois de reiniciar o app. Desligado, sempre abre na primeira">
          <Toggle checked={settings.rememberTab} onChange={(rememberTab) => update({ rememberTab })} />
        </Row>
        <Row label="Toque no trackpad" hint="Um clique leve sentido no dedo quando a Island abre ou fecha">
          <Toggle checked={settings.haptics} onChange={(haptics) => update({ haptics })} />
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
  const [locating, setLocating] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const locate = () => {
    setLocating(true);
    setError(null);
    native
      .weatherLocate()
      .then((p) => {
        onPick(p);
        setText(p.label);
      })
      .catch((e) => setError(String(e?.message ?? e)))
      .finally(() => setLocating(false));
  };

  useEffect(() => {
    if (!open || text.trim().length < 2) return setPlaces([]);
    const id = setTimeout(() => native.weatherSearch(text).then(setPlaces).catch(() => setPlaces([])), 300);
    return () => clearTimeout(id);
  }, [text, open]);

  return (
    <div className="st-city">
      <div className="st-city-line">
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
        <button className="st-button" onClick={locate} disabled={locating}>
          {locating ? "Localizando…" : "Usar minha localização"}
        </button>
      </div>
      {error && <div className="st-city-error">{error}</div>}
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
          <Note>Enquanto algum app estiver com áudio aberto, o macOS mostra o indicador de gravação de áudio. Pede a mesma permissão do equalizer do Spotify.</Note>
        )}
      </FeatureCard>

      <FeatureCard
        icon={<CalendarIcon />}
        title="Agenda"
        description="Eventos do Calendário e lembretes com hora"
        checked={settings.showAgenda}
        onChange={(showAgenda) => update({ showAgenda })}
      >
        <Row label="Avisar antes de um evento" hint="A Island abre sozinha e toca o som">
          <Segmented
            value={String(settings.calendarLeadMin)}
            onChange={(v) => update({ calendarLeadMin: Number(v) })}
            options={[
              { value: "0", label: "Nunca" },
              { value: "5", label: "5 min" },
              { value: "10", label: "10 min" },
              { value: "15", label: "15 min" },
              { value: "30", label: "30 min" },
            ]}
          />
        </Row>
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
        <Row label="Som dos avisos" hint="Também toca nos lembretes e nos eventos">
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
        <Row label="Consultar o limite na conta" hint="Usa o token do Claude Code no Keychain e pergunta à Anthropic (api.anthropic.com), como o /usage. O token só fica na memória">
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
        <Row label="Cidade" hint="Digite e escolha uma da lista, ou use a localização. Só a posição aproximada da cidade vai pra internet">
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
        description="Botões que abrem painéis dos Ajustes do Sistema"
        checked={settings.showShortcuts}
        onChange={(showShortcuts) => update({ showShortcuts })}
      >
        <Chips options={SHORTCUTS.map((s) => ({ value: s.id, label: s.label }))} selected={settings.shortcuts} max={12} onChange={(shortcuts) => update({ shortcuts })} />
      </FeatureCard>
    </>
  );
}

/* ---------- Mensagens ---------- */

const PRIVACY_FULL_DISK = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles";

function MessagesPage({ settings, update }: { settings: Settings; update: Update }) {
  const [status, setStatus] = useState<NotificationsStatus>("off");
  const on = settings.showNotifications;
  useEffect(() => {
    if (!on) return setStatus("off");
    const load = () => native.notificationsStatus().then(setStatus);
    load();
    const id = setInterval(load, 2000);
    return () => clearInterval(id);
  }, [on]);

  return (
    <>
      <FeatureCard
        icon={<MessagesIcon />}
        title="Avisar mensagens"
        description="A Island abre quando chega uma mensagem do WhatsApp ou do Discord. O app lê as notificações do macOS só aqui no seu computador e não guarda nada"
        checked={on}
        onChange={(showNotifications) => update({ showNotifications })}
      >
        <Row label="WhatsApp">
          <Toggle checked={settings.notifyWhatsApp} onChange={(notifyWhatsApp) => update({ notifyWhatsApp })} />
        </Row>
        <Row label="Discord">
          <Toggle checked={settings.notifyDiscord} onChange={(notifyDiscord) => update({ notifyDiscord })} />
        </Row>
        <Row label="Esconder o texto" hint='Mostra só "Nova mensagem"'>
          <Toggle checked={settings.notifyHideText} onChange={(notifyHideText) => update({ notifyHideText })} />
        </Row>
      </FeatureCard>

      {on && (
        <Section title="Situação">
          {status === "needs-access" ? (
            <Row label="Falta liberar o acesso" hint="Ative o Dynamic Lite em Acesso Total ao Disco e reabra o app">
              <button className="st-button st-button-primary" onClick={() => native.openSystemSettings(PRIVACY_FULL_DISK)}>
                Abrir Privacidade
              </button>
            </Row>
          ) : status === "unreadable" ? (
            <Row label="Formato não reconhecido" hint="O acesso está liberado, mas este macOS guarda as notificações de um jeito que o app ainda não entende" />
          ) : (
            <Row label={status === "ok" ? "Funcionando" : "Verificando…"} hint="Só chega o que o app (WhatsApp, Discord) manda como notificação. Não dá pra responder pela Island" />
          )}
        </Section>
      )}
    </>
  );
}

/* ---------- Estrutura ---------- */

type PageId = "general" | "appearance" | "behavior" | "tabs" | "messages";
const PAGES: { id: PageId; label: string; icon: ReactNode }[] = [
  { id: "general", label: "Geral", icon: <GeneralIcon /> },
  { id: "appearance", label: "Aparência", icon: <AppearanceIcon /> },
  { id: "behavior", label: "Comportamento", icon: <BehaviorIcon /> },
  { id: "tabs", label: "Abas", icon: <TabsIcon /> },
  { id: "messages", label: "Mensagens", icon: <MessagesIcon /> },
];

export function SettingsApp() {
  const { settings, update } = useSettings();
  const platform = usePlatform();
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

  if (!settings || !platform) return null;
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
        {page === "appearance" && <AppearancePage settings={settings} update={update} glassSupported={platform.glassSupported} />}
        {page === "behavior" && <BehaviorPage settings={settings} update={update} />}
        {page === "tabs" && <TabsPage settings={settings} update={update} />}
        {page === "messages" && <MessagesPage settings={settings} update={update} />}
      </main>
    </div>
  );
}
