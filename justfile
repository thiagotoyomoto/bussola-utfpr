set dotenv-load

# Módulo da API Go. Use `just api <recipe>` ou `just api::<recipe>`.
# A receita `just api import-utfpr-staff` importa a organização UTFPR, a
# unidade organizacional e os professores (idempotente).
mod api 'services/api'

# Lista as receitas disponíveis.
default:
    @just --list
