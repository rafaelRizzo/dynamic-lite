import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./App";
import { SettingsApp } from "./settings/SettingsApp";
import "./styles.css";

// mesmo bundle pras duas janelas; a URL decide qual UI montar
const view = new URLSearchParams(location.search).get("view") === "settings" ? "settings" : "island";
document.documentElement.dataset.view = view;

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>{view === "settings" ? <SettingsApp /> : <App />}</React.StrictMode>,
);
