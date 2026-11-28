// Placeholder para dev (`vite dev` serve este arquivo como-is).
//
// Na imagem prod, o entrypoint (`docker-entrypoint.d/30-config-js.sh`)
// REGERA este arquivo no startup do container a partir de `$API_BASE_URL`:
//   window.__APP_CONFIG__ = { API_BASE_URL: "..." };
//
// Deixar como objeto vazio aqui faz o front cair para `VITE_API_BASE_URL`
// (build-time) quando o `config.js` gerado não existe.
window.__APP_CONFIG__ = window.__APP_CONFIG__ || {};
