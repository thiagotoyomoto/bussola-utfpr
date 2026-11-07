#!/usr/bin/env bash
# Instala o driver do Playwright esperado pelo playwright-go v0.6000.0.
#
# O downloader embutido na biblioteca usa mirrors antigos que não servem mais o
# zip do driver; por isso baixamos o pacote playwright-core direto do npm e
# montamos o diretório que o playwright-go espera:
#
#   ~/.cache/ms-playwright-go/<versão>/
#   ├── node        (link para o Node do sistema)
#   └── package/    (playwright-core: cli.js, lib/...)
#
# O Chromium não é baixado aqui: o módulo usa LATTES_CHROMIUM_PATH ou
# BUSSOLA_LATTES_CHROMIUM_PATH (definido no devenv.nix). Sem esses caminhos, o
# Playwright usaria o Chromium empacotado, que pode ser instalado com
# PLAYWRIGHT_INSTALL_BROWSER=1 (quando a revisão estiver disponível no CDN).
set -euo pipefail

# Deve casar com playwrightCliVersion de github.com/playwright-community/playwright-go v0.6000.0.
playwright_version="${PLAYWRIGHT_VERSION:-1.60.0}"
cache_root="${XDG_CACHE_HOME:-$HOME/.cache}/ms-playwright-go/${playwright_version}"
node_bin="${PLAYWRIGHT_NODEJS_PATH:-$(command -v node || true)}"

if [[ -z "$node_bin" ]]; then
  echo "node não encontrado; instale o Node.js ou defina PLAYWRIGHT_NODEJS_PATH" >&2
  exit 1
fi

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

echo "Instalando playwright-core ${playwright_version} em ${cache_root}..."
rm -rf "$cache_root"
mkdir -p "$cache_root/package"
curl -fsSL \
  "https://registry.npmjs.org/playwright-core/-/playwright-core-${playwright_version}.tgz" \
  -o "$tmp_dir/playwright-core.tgz"
tar -xzf "$tmp_dir/playwright-core.tgz" -C "$cache_root/package" --strip-components=1
ln -sfn "$node_bin" "$cache_root/node"

"$cache_root/node" "$cache_root/package/cli.js" --version

if [[ "${PLAYWRIGHT_INSTALL_BROWSER:-0}" == "1" ]]; then
  echo "Baixando Chromium ${playwright_version}..."
  "$cache_root/node" "$cache_root/package/cli.js" install chromium
fi

echo "Driver instalado. Chromium: ${LATTES_CHROMIUM_PATH:-${BUSSOLA_LATTES_CHROMIUM_PATH:-empacotado}}"
