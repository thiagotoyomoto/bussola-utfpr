/// <reference types="vite/client" />

interface BussolaAppConfig {
  API_BASE_URL?: unknown
}

interface Window {
  __APP_CONFIG__?: BussolaAppConfig
}
