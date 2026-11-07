set dotenv-load

# Módulo da API Go. Use `just api <recipe>` ou `just api::<recipe>`.
mod api 'services/api'

# Lista as receitas disponíveis.
default:
    @just --list
