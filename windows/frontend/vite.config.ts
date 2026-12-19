import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";

// CSP só no build: o dev do Vite precisa de script inline (React Refresh)
const csp: Plugin = {
  name: "csp",
  apply: "build",
  transformIndexHtml: () => [
    {
      tag: "meta",
      attrs: {
        "http-equiv": "Content-Security-Policy",
        content:
          "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://i.scdn.co https://i.ytimg.com; connect-src 'self'; object-src 'none'; base-uri 'none'",
      },
      injectTo: "head-prepend",
    },
  ],
};

export default defineConfig({
  server: { host: "127.0.0.1", strictPort: true },
  plugins: [react(), csp],
});
