set dotenv-load

# Módulo da API Go. Use `just api <recipe>` ou `just api::<recipe>`.
# A receita `just api import-utfpr-staff` importa a organização UTFPR, a
# unidade organizacional e os professores (idempotente).
mod api 'services/api'

# Binario compose (override: COMPOSE="podman compose" just conduit-up).
compose := env_var_or_default("COMPOSE", "docker compose")

# Garante CONDUIT_API_TOKEN no .env (gera com openssl se ausente) e mostra o valor.
conduit-token:
    @bash -c 'v="$(grep -E "^CONDUIT_API_TOKEN=" .env 2>/dev/null | cut -d= -f2-)"; if [ -z "$v" ]; then sed -i "/^CONDUIT_API_TOKEN=/d" .env 2>/dev/null; t="$(openssl rand -hex 32)"; printf "CONDUIT_API_TOKEN=%s\n" "$t" >> .env; echo "CONDUIT_API_TOKEN gerado no .env (gitignored)"; fi; echo "CONDUIT_API_TOKEN=$(grep -E "^CONDUIT_API_TOKEN=" .env | cut -d= -f2-)"'

# Sobe o conduit (gera o token se preciso).
conduit-up *args: conduit-token
    {{compose}} up -d --build conduit {{args}}

# Lista as receitas disponíveis.
default:
    @just --list
