import { motion } from "motion/react";
import { useEffect, useState } from "react";
import type { Panel } from "../../activities/types";
import { rise } from "../../lib/motion";
import { native, type Settings, type Weather } from "../../lib/native";
import { WeatherIcon } from "../icons";

const DropIcon = () => (
  <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden>
    <path d="M12 2.5s6.5 6.6 6.5 11.5a6.5 6.5 0 0 1-13 0C5.5 9.1 12 2.5 12 2.5Z" />
  </svg>
);

const WIDTH = 440;
const HEIGHT = 168;
const REFRESH_MS = 20 * 60_000;

/** Código WMO da Open-Meteo: texto e emoji (noite troca o sol pela lua). */
function describe(code: number, day: boolean): { label: string; icon: string } {
  if (code === 0) return { label: "Céu limpo", icon: day ? "☀️" : "🌙" };
  if (code <= 2) return { label: "Poucas nuvens", icon: day ? "🌤️" : "☁️" };
  if (code === 3) return { label: "Nublado", icon: "☁️" };
  if (code <= 48) return { label: "Neblina", icon: "🌫️" };
  if (code <= 57) return { label: "Garoa", icon: "🌦️" };
  if (code <= 67) return { label: "Chuva", icon: "🌧️" };
  if (code <= 77) return { label: "Neve", icon: "❄️" };
  if (code <= 82) return { label: "Pancadas de chuva", icon: "🌧️" };
  if (code <= 86) return { label: "Neve", icon: "❄️" };
  return { label: "Tempestade", icon: "⛈️" };
}

const deg = (n: number) => `${Math.round(n)}°`;
const mm = (n: number) => `${n.toLocaleString("pt-BR", { maximumFractionDigits: 1 })} mm`;

/** Resumo curto da chuva do dia, e a hora mais provável quando vai chover. */
function rainSummary(w: Weather): { text: string; wet: boolean; hint: string | null } {
  if (w.rainChance < 20 && w.rainMm < 0.1) return { text: "Sem chuva hoje", wet: false, hint: null };
  const peak = w.hours.reduce<Weather["hours"][number] | null>((best, h) => (h.rain >= 50 && (!best || h.rain > best.rain) ? h : best), null);
  return {
    text: `${w.rainChance}% de chuva${w.rainMm >= 0.1 ? ` · ${mm(w.rainMm)}` : ""}`,
    wet: w.rainChance >= 50,
    hint: peak ? `Pico às ${peak.time.slice(0, 2)}h` : null,
  };
}

/** Último resultado: ao voltar pra aba mostra na hora e atualiza por baixo. */
let last: { city: string; weather: Weather } | null = null;

function Expanded({ topInset, city }: { topInset: number; city: string }) {
  const [weather, setWeather] = useState<Weather | null>(last && last.city === city ? last.weather : null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const load = () =>
      native
        .weatherGet()
        .then((w) => {
          last = { city, weather: w };
          setWeather(w);
          setError(null);
        })
        .catch((e) => setError(String(e?.message ?? e)));
    load();
    const id = setInterval(load, REFRESH_MS);
    return () => clearInterval(id);
  }, [city]);

  if (!weather) {
    return (
      <div className="wx-expanded" style={{ paddingTop: topInset }}>
        <div className="wx-empty">{error ?? "Buscando o clima…"}</div>
      </div>
    );
  }
  const now = describe(weather.code, weather.day);
  const rain = rainSummary(weather);
  return (
    <div className="wx-expanded" style={{ paddingTop: topInset }}>
      <div className="wx-now">
        <div className="wx-main">
          <span className="wx-icon">{now.icon}</span>
          <span className="wx-temp">{deg(weather.temp)}</span>
        </div>
        <div className="wx-label">{now.label}</div>
        <div className="wx-sub" data-tip={weather.city} data-tip-overflow>{weather.city}</div>
        <div className="wx-stats">
          <span data-tip="Mínima e máxima do dia">↓{deg(weather.min)} ↑{deg(weather.max)}</span>
          <span data-tip="Sensação térmica">sens. {deg(weather.feels)}</span>
          <span data-tip="Umidade do ar">{weather.humidity}% umid.</span>
        </div>
      </div>
      <div className="wx-forecast">
        <div className="wx-rain" data-wet={rain.wet}>
          <DropIcon />
          <span className="wx-rain-text">{rain.text}</span>
          {rain.hint && <span className="wx-rain-hint">{rain.hint}</span>}
        </div>
        <div className="wx-hours">
          {weather.hours.map((h, i) => (
            <motion.div key={h.time} {...rise(i)} className="wx-hour" data-wet={h.rain >= 50} data-tip={h.mm >= 0.1 ? `${h.rain}% · ${mm(h.mm)}` : `${h.rain}% de chance de chuva`}>
              <span className="wx-hour-time">{h.time.slice(0, 2)}h</span>
              <span className="wx-hour-icon">{describe(h.code, true).icon}</span>
              <span className="wx-hour-temp">{deg(h.temp)}</span>
              <span className="wx-bar" aria-hidden>
                <i style={{ height: `${Math.max(h.rain, h.rain > 0 ? 8 : 0)}%` }} />
              </span>
              <span className="wx-hour-rain">{h.rain}%</span>
            </motion.div>
          ))}
        </div>
      </div>
    </div>
  );
}

/** Clima da cidade escolhida nos Ajustes (Open-Meteo); só consulta com a aba aberta. */
export function useWeatherPanel(settings: Settings): Panel | null {
  if (!settings.showWeather) return null;
  return {
    id: "weather",
    label: "Clima",
    icon: <WeatherIcon />,
    expanded: ({ topInset }) => <Expanded topInset={topInset} city={`${settings.weatherLat},${settings.weatherLon}`} />,
    expandedSize: { width: WIDTH, height: HEIGHT },
  };
}
