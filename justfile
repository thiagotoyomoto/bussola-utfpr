set dotenv-load

mod api 'services/api'
mod web 'services/web'

# Lista as receitas disponíveis.
default:
    @just --list
