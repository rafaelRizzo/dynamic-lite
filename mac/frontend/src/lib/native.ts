import { Call, Events } from "@wailsio/runtime";

type UnlistenFn = () => void;

const invoke = <T,>(method: string, ...args: unknown[]): Promise<T> => Call.ByName(`main.App.${method}`, ...args);

/** Limite do GIF do equalizer (50 MB); o Go confere de novo. */
export const MAX_GIF_BYTES = 50 * 1024 * 1024;

export type Notch ={ width: number; height: number; hasNotch: boolean };

export type PlayerStatus = "closed" | "stopped" | "playing" | "paused";

export type Track = {
  id: string;
  name: string;
  artist: string;
  album: string;
  artworkUrl: string;
  /** segundos */
  duration: number;
};

export type PlayerState = {
  status: PlayerStatus;
  track: Track | null;
  /** segundos, no momento da leitura */
  position: number;
  /** 0-100 */
  volume: number;
  shuffle: boolean;
  /** `track` (repetir a faixa) é emulado pelo app; o Spotify só tem repetir liga/desliga */
  repeat: Repeat;
};

/** O que está tocando fora do Spotify. Só `app` é garantido. */
export type SystemMedia = {
  /** app com o áudio (navegador, player...) */
  app: string;
  /** aba tocando, em navegador com site reconhecido */
  title: string | null;
  site: string | null;
  artworkUrl: string | null;
};

export type Repeat = "off" | "context" | "track";

export type Style = "black" | "translucent" | "glass" | "themed";

export type LyricsResult = { syncedLyrics: string | null; plainLyrics: string | null };

export type ShelfKind = "audio" | "image" | "file";
export type ShelfItem = {
  id: string;
  name: string;
  /** cópia guardada pelo app */
  path: string;
  size: number;
  kind: ShelfKind;
  addedAt: number;
  /** pasta do arquivo original, se ainda existe: onde o conversor grava */
  outDir: string | null;
};
export type ConvertFormat = "wav" | "wav-ulaw" | "wav-alaw" | "gsm" | "wav-gsm" | "mp3";
export type ConvertOptions = {
  format: ConvertFormat;
  sampleRate?: number | null;
  channels?: number | null;
  bitrate?: number | null;
  normalize: boolean;
};
export type Converted = { path: string; bytes: number; seconds: number };
export type ConvertProgress = { job: string; fraction: number };

export type Settings = {
  style: Style;
  /** 0.6-1, só no Style Translucent */
  opacity: number;
  expandOn: "hover" | "click";
  hoverDelayMs: number;
  /** espera depois que o mouse sai antes de fechar; voltar nesse intervalo cancela */
  hoverExitDelayMs: number;
  hideIdleWithoutNotch: boolean;
  accent: "artwork" | "white";
  equalizerStyle: "bars" | "gif";
  /** quadros por segundo das barras: 15, 24, 30 ou 60 */
  equalizerFps: number;
  /** com o Spotify parado, equalizer e Island seguem o áudio de qualquer app */
  systemAudio: boolean;
  /** lado do GIF em px */
  equalizerGifSize: number;
  /** tamanho do GIF salvo, 0 = nenhum. Só o Go escreve */
  equalizerGifBytes: number;
  /** muda a cada GIF novo; chave de recarga */
  equalizerGifRev: number;
  haptics: boolean;
  /** reabre na última aba usada, inclusive depois de reiniciar o app */
  rememberTab: boolean;
  showMenuBarIcon: boolean;
  /** "auto", "main" ou o nome da tela */
  display: string;
  allSpaces: boolean;
  hideInMissionControl: boolean;
  autoUpdate: boolean;
  showClaudeUsage: boolean;
  /** consulta o limite direto na conta (token do Keychain) em vez de só ler o arquivo do statusline */
  claudeLiveLimits: boolean;
  showAgenda: boolean;
  /** avisa N min antes de cada evento do Calendário; 0 desliga */
  calendarLeadMin: number;
  showPomodoro: boolean;
  /** minutos */
  focusMin: number;
  shortBreakMin: number;
  longBreakMin: number;
  /** pausa longa a cada N focos */
  longEvery: number;
  autoStartNext: boolean;
  /** nome de um som de /System/Library/Sounds */
  sfx: string;
  /** 0.1-1 */
  sfxVolume: number;
  showBluetooth: boolean;
  /** botão de letra sincronizada no Now Playing */
  showLyrics: boolean;
  /** ajuste de sincronia da letra em ms: positivo adianta, negativo atrasa */
  lyricsOffsetMs: number;
  /** aba Arquivos (prateleira + conversor de áudio) */
  showFiles: boolean;
  /** toca o som do app ao terminar uma conversão */
  convertSound: boolean;
  showShortcuts: boolean;
  /** ids de `panels/shortcuts/catalog.ts`, na ordem da grade */
  shortcuts: string[];
  /** histórico dos últimos textos e imagens copiados, só na memória */
  showClipboard: boolean;
  showWeather: boolean;
  /** nome escolhido na busca; as coordenadas vêm junto */
  weatherCity: string;
  weatherLat: number;
  weatherLon: number;
  /** avisa mensagens do WhatsApp e do Discord lendo as notificações do macOS (precisa de Acesso Total ao Disco) */
  showNotifications: boolean;
  notifyWhatsApp: boolean;
  notifyDiscord: boolean;
  /** mostra "Nova mensagem" em vez do texto */
  notifyHideText: boolean;
};

export type PomodoroPhase = "focus" | "short" | "long";

export type PomodoroState = {
  status: "idle" | "running" | "paused";
  phase: PomodoroPhase;
  /** epoch ms em que a fase acaba (só `running`) */
  endsAt: number;
  /** ms que faltavam quando pausou (só `paused`) */
  remainingMs: number;
  /** focos concluídos desde a última pausa longa */
  cycle: number;
};

/** Aviso que a Island abre sozinha pra mostrar. */
export type Alert = {
  kind: "pomodoro" | "reminder" | "event" | "message";
  title: string;
  body: string | null;
  /** Pomodoro: a próxima fase já começou (auto-iniciar) */
  started: boolean;
  /** Lembrete: pra adiar ou concluir */
  reminderId: number | null;
  /** Lembrete repetido: o aviso só oferece adiar, concluir apagaria a série */
  repeats: boolean;
  /** Mensagem: app de origem e quantas foram juntadas neste aviso */
  app?: string;
  count?: number;
};

export type WeatherHour = { time: string; temp: number; code: number; rain: number; mm: number };
export type Weather = {
  city: string;
  temp: number;
  feels: number;
  /** código WMO da Open-Meteo */
  code: number;
  day: boolean;
  humidity: number;
  wind: number;
  min: number;
  max: number;
  /** maior chance de chuva do dia (%) e total previsto (mm) */
  rainChance: number;
  rainMm: number;
  hours: WeatherHour[];
};

export type Place = { label: string; lat: number; lon: number };

/** Texto copiado, ou imagem (miniatura em data URL, text vazio). */
export type ClipItem = { id: number; text: string; image?: string };

export type NotificationsStatus = "off" | "ok" | "needs-access" | "unreadable";

export type Reminder = {
  id: number;
  text: string;
  /** epoch ms */
  at: number;
  /** o aviso já foi dado; fica na lista até ser concluído */
  fired: boolean;
  repeat?: "daily" | "weekly" | "weekdays";
};

export type CalendarAccess = "undetermined" | "granted" | "denied";

export type CalendarEvent = {
  /** recorrentes repetem o id: a chave única é `id` + `start` */
  id: string;
  title: string;
  /** epoch ms */
  start: number;
  end: number;
  allDay: boolean;
  calendar: string;
  location: string | null;
};

export type UsageTotals = {
  input: number;
  output: number;
  cacheWrite: number;
  cacheRead: number;
  /** USD estimado */
  cost: number;
  messages: number;
};

/** Limite do plano: quanto já foi usado e quando reinicia. */
export type UsageLimit = {
  /** 0-100 */
  used: number;
  /** epoch ms */
  resetsAt: number;
};

export type UsageLimits = {
  fiveHour: UsageLimit | null;
  sevenDay: UsageLimit | null;
  /** quando o dado foi obtido (epoch ms) */
  updatedAt: number;
  /** veio da consulta direta à conta, não do arquivo do statusline */
  live: boolean;
};

export type ClaudeUsage = {
  today: UsageTotals;
  /** limites reais do plano; null se nem a conta nem o arquivo do statusline deram dado */
  limits: UsageLimits | null;
  /** por que a consulta direta à conta falhou (o arquivo do statusline cobre) */
  liveError: "keychain" | "expired" | "network" | null;
  /** bloco de 5h em andamento; null se não houve uso nas últimas 5h */
  block: { start: number; end: number; totals: UsageTotals } | null;
};

/** Dispositivo Bluetooth pareado; `battery` 0-100, null se ele não informa. */
export type BluetoothBattery = { id: string; name: string; battery: number | null; connected: boolean };

export type UpdateInfo = { version: string; currentVersion: string; notes: string | null };

export type Platform = { glassSupported: boolean };

/** Forma da Island centrada no topo da janela, Ears incluídas. */
export type IslandShape = { width: number; height: number; radius: number; ear: number };

export type SpotifyAction = "playpause" | "next" | "previous";

const on =
  <T,>(event: string) =>
  (cb: (payload: T) => void): Promise<UnlistenFn> =>
    Promise.resolve(Events.On(event, (e) => cb(e.data as T)));

/** O runtime do Wails marca o alvo com uma classe enquanto há arquivos arrastados por cima. */
function onFileDrag(cb: (dragging: boolean) => void): Promise<UnlistenFn> {
  const root = document.getElementById("root")!;
  let dragging = false;
  const observer = new MutationObserver(() => {
    const now = root.classList.contains("file-drop-target-active");
    if (now !== dragging) cb((dragging = now));
  });
  observer.observe(root, { attributes: true, attributeFilter: ["class"] });
  return Promise.resolve(() => observer.disconnect());
}

/** Ponte com o backend Go: comandos e eventos. */
export const native = {
  getVersion: () => invoke<string>("GetVersion"),
  getNotch: () => invoke<Notch>("GetNotch"),
  setIslandSize: (width: number, height: number) => invoke<void>("SetIslandSize", width, height),
  getPlatform: () => invoke<Platform>("GetPlatform"),
  listDisplays: () => invoke<string[]>("ListDisplays"),
  /** `target` null recolhe o vidro de volta pra `rest` (Compact/Idle) e esconde. */
  setGlass: (target: IslandShape | null, rest: IslandShape) => invoke<void>("SetGlass", target, rest),
  haptic: () => invoke<void>("Haptic"),
  /** só URLs `x-apple.systempreferences:` */
  openSystemSettings: (url: string) => invoke<void>("OpenSystemSettings", url),
  getUpdate: () => invoke<UpdateInfo | null>("GetUpdate"),
  checkUpdate: () => invoke<UpdateInfo | null>("CheckUpdate"),
  /** baixa, instala e reabre o app (não retorna em caso de sucesso) */
  installUpdate: () => invoke<void>("InstallUpdate"),
  getSettings: () => invoke<Settings>("GetSettings"),
  setSettings: (value: Settings) => invoke<void>("SetSettings", value),
  pomodoroState: () => invoke<PomodoroState>("PomodoroState"),
  pomodoroStart: () => invoke<PomodoroState>("PomodoroStart"),
  pomodoroPause: () => invoke<PomodoroState>("PomodoroPause"),
  pomodoroReset: () => invoke<PomodoroState>("PomodoroReset"),
  /** pula a fase atual, sem som */
  pomodoroSkip: () => invoke<PomodoroState>("PomodoroSkip"),
  remindersList: () => invoke<Reminder[]>("RemindersList"),
  remindersAdd: (text: string, at: number, repeat = "") => invoke<Reminder[]>("RemindersAdd", text, at, repeat),
  remindersSnooze: (id: number, minutes: number) => invoke<Reminder[]>("RemindersSnooze", id, minutes),
  /** concluir e apagar são a mesma coisa */
  remindersDone: (id: number) => invoke<Reminder[]>("RemindersDone", id),
  calendarAccess: () => invoke<CalendarAccess>("CalendarAccess"),
  /** mostra o diálogo de permissão do macOS e espera a resposta */
  calendarRequestAccess: () => invoke<CalendarAccess>("CalendarRequestAccess"),
  calendarEvents: (start: number, end: number) => invoke<CalendarEvent[]>("CalendarEvents", start, end),
  /** `dayStart`: meia-noite local, epoch ms */
  weatherLocate: () => invoke<Place>("WeatherLocate"),
  weatherSearch: (query: string) => invoke<Place[]>("WeatherSearch", query),
  weatherGet: () => invoke<Weather>("WeatherGet"),
  clipboardList: () => invoke<ClipItem[]>("ClipboardList"),
  clipboardCopy: (id: number) => invoke<void>("ClipboardCopy", id),
  clipboardRemove: (id: number) => invoke<void>("ClipboardRemove", id),
  /** imagem completa como data URL; vazio se o item já saiu do histórico */
  clipboardImage: (id: number) => invoke<string>("ClipboardImage", id),
  clipboardClear: () => invoke<void>("ClipboardClear"),
  openMessageApp: (name: string) => invoke<void>("OpenMessageApp", name),
  notificationsStatus: () => invoke<NotificationsStatus>("NotificationsStatus"),
  bluetoothBatteries: () => invoke<BluetoothBattery[]>("BluetoothBatteries"),
  claudeUsage: (dayStart: number) => invoke<ClaudeUsage>("ClaudeUsage", dayStart),
  listSounds: () => invoke<string[]>("ListSounds"),
  playSound: (name: string, volume: number) => invoke<void>("PlaySound", name, volume),
  getAutostart: () => invoke<boolean>("GetAutostart"),
  setAutostart: (enabled: boolean) => invoke<boolean>("SetAutostart", enabled),
  spotifyState: () => invoke<PlayerState>("SpotifyState"),
  spotifyControl: (action: SpotifyAction) => invoke<void>("SpotifyControl", action),
  spotifySeek: (position: number) => invoke<void>("SpotifySeek", position),
  spotifyVolume: (volume: number) => invoke<void>("SpotifyVolume", volume),
  spotifyShuffle: (enabled: boolean) => invoke<void>("SpotifyShuffle", enabled),
  spotifyRepeat: (mode: Repeat) => invoke<void>("SpotifyRepeat", mode),
  /** Traz o Spotify pra frente na faixa (`spotify:track:...`), sem mexer na reprodução. */
  spotifyOpen: (uri: string) => invoke<void>("SpotifyOpen", uri),
  shelfList: () => invoke<ShelfItem[]>("ShelfList"),
  /** Copia os arquivos pra prateleira (pastas são ignoradas) e devolve a prateleira inteira. */
  shelfAdd: (paths: string[]) => invoke<ShelfItem[]>("ShelfAdd", paths),
  /** Guarda a imagem da área de transferência; erro com mensagem pronta se não houver. */
  shelfPasteImage: () => invoke<ShelfItem[]>("ShelfPasteImage"),
  /** Abre o seletor de arquivos do sistema (começa em Downloads). */
  shelfPick: () => invoke<ShelfItem[]>("ShelfPick"),
  shelfRemove: (id: string) => invoke<ShelfItem[]>("ShelfRemove", id),
  shelfClear: () => invoke<ShelfItem[]>("ShelfClear"),
  shelfOpen: (id: string) => invoke<void>("ShelfOpen", id),
  shelfReveal: (id: string) => invoke<void>("ShelfReveal", id),
  revealFile: (path: string) => invoke<void>("RevealFile", path),
  /** Converte um áudio e grava ao lado do original (`outDir` vazio: ao lado do arquivo guardado). */
  convertAudio: (job: string, input: string, outDir: string | null, suffix: string, options: ConvertOptions) => invoke<Converted>("ConvertAudio", job, input, outDir, suffix, options),
  onConvertProgress: on<ConvertProgress>("convert://progress"),
  /** Arquivos do sistema estão sendo arrastados por cima da Island. */
  onShelfDrag: onFileDrag,
  /** A prateleira inteira, depois de soltar arquivos (o Go guarda a cópia). */
  onShelfChanged: on<ShelfItem[]>("shelf://changed"),
  /** Soltar falhou: mensagem pronta. */
  onShelfError: on<string>("shelf://error"),
  /** Letra da faixa na LRCLIB (`null` = não existe); erro = serviço ou rede fora. */
  lyricsGet: (title: string, artist: string, album: string, duration: number) => invoke<LyricsResult | null>("LyricsGet", title, artist, album, duration),
  onNotch: on<Notch>("island://notch"),
  onHover: on<boolean>("island://hover"),
  /** Algo foi arrastado do sistema pra cima da Island (botão apertado ao entrar). */
  onDragIn: on<boolean>("island://drag"),
  onSpotify: on<PlayerState>("spotify://state"),
  /** Abre o seletor nativo (só .gif); o Go valida assinatura e limite. `false` = cancelou; erro vem como mensagem pronta. */
  equalizerGifPick: () => invoke<boolean>("EqualizerGifPick"),
  equalizerGifRemove: () => invoke<void>("EqualizerGifRemove"),
  equalizerGifRead: () => invoke<string>("EqualizerGifRead").then((b) => Uint8Array.from(atob(b), (c) => c.charCodeAt(0)).buffer),
  /** Há som audível no sistema (só com `systemAudio` ligado e o Spotify parado). */
  equalizerSystemActive: () => invoke<boolean>("EqualizerSystemActive"),
  onSystemAudio: on<boolean>("equalizer://system"),
  systemMedia: () => invoke<SystemMedia | null>("SystemMedia"),
  onSystemMedia: on<SystemMedia | null>("equalizer://media"),
  /** Equalizer ao vivo: 4 bandas 0-1 (grave → agudo), na taxa do ajuste `equalizerFps` enquanto toca. Não chega sem permissão/macOS < 14.2. */
  onLevels: on<number[]>("equalizer://levels"),
  onSettings: on<Settings>("settings://changed"),
  onPomodoro: on<PomodoroState>("pomodoro://state"),
  onReminders: on<Reminder[]>("reminders://changed"),
  onClipboard: on<ClipItem[]>("clipboard://changed"),
  onAlert: on<Alert>("alert://fired"),
  onUpdate: on<UpdateInfo | null>("update://available"),
  onUpdateInstalling: on<null>("update://installing"),
};

/** Assina um evento no useEffect sem vazar listener se o componente desmontar antes do `listen` resolver. */
export function subscribe(pending: Promise<UnlistenFn>): () => void {
  let unlisten: UnlistenFn | undefined;
  let disposed = false;
  pending.then((fn) => (disposed ? fn() : (unlisten = fn)));
  return () => {
    disposed = true;
    unlisten?.();
  };
}
