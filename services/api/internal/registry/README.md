# Módulo `registry`

Cadastro de instituições, departamentos, professores, disponibilidade para
orientação de TCC e temas de TCC.

## Camadas

```text
domain/      entidades, erros e portas (Store)
app/         casos de uso e validação
store/       adapter Postgres (institutions, academic_terms, departments,
             professors, professor_tcc_availability, professor_tcc_themes)
transport/   handlers HTTP
```

## Endpoints

### Instituições

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/institution` | Lista instituições ativas |
| `GET` | `/institution/{institution_id}` | Busca uma instituição |
| `POST` | `/institution` | Cria uma instituição (`{"name":"..."}`) |
| `PATCH` | `/institution/{institution_id}` | Atualiza uma instituição (`{"name":"..."}`) |

### Períodos letivos (`AcademicTerm`)

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/institution/{institution_id}/academic-term` | Lista períodos letivos |
| `GET` | `/institution/{institution_id}/academic-term/{academic_term_id}` | Busca um período |
| `POST` | `/institution/{institution_id}/academic-term` | Cria um período letivo |
| `PATCH` | `/institution/{institution_id}/academic-term/{academic_term_id}` | Atualiza um período letivo |

Exemplo de criação:

```json
{
  "year": 2026,
  "term": 1,
  "name": "2026/1",
  "starts_on": "2026-03-01",
  "ends_on": "2026-07-15"
}
```

### Departamentos

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/institution/{institution_id}/department` | Lista departamentos |
| `GET` | `/institution/{institution_id}/department/{department_id}` | Busca um departamento |
| `POST` | `/institution/{institution_id}/department` | Cria um departamento (`{"name":"..."}`) |
| `PATCH` | `/institution/{institution_id}/department/{department_id}` | Atualiza um departamento (`{"name":"..."}`) |

### Professores

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/professor` | Lista professores |
| `GET` | `/professor/{professor_id}` | Busca um professor |
| `POST` | `/professor` | Cria um professor |
| `PATCH` | `/professor/{professor_id}` | Atualiza um professor |

Exemplo de criação:

```json
{
  "department_id": "018f...",
  "full_name": "Nome Completo",
  "availability": {
    "academic_term_id": "018f...",
    "available": true,
    "max_students": 3,
    "notes": "Preferência por TCC 1"
  }
}
```

A disponibilidade é única por par **professor + período letivo**, permitindo
manter o histórico por semestre. A resposta do professor expõe `availabilities`
como lista. Para atualizar uma disponibilidade existente, envie o
`academic_term_id` correspondente no `PATCH /professor/{professor_id}`.

### Temas de TCC

| Método | Rota | Descrição |
| --- | --- | --- |
| `GET` | `/professor/{professor_id}/theme` | Lista temas do professor |
| `GET` | `/professor/{professor_id}/theme/{theme_id}` | Busca um tema |
| `POST` | `/professor/{professor_id}/theme` | Cria um tema |
| `PATCH` | `/professor/{professor_id}/theme/{theme_id}` | Atualiza um tema |

## Erros

- `400 Bad Request`: JSON inválido, UUID inválido ou campo obrigatório ausente.
- `404 Not Found`: instituição, período letivo, departamento, professor ou tema inexistente.
- `409 Conflict`: violação de unicidade/chave estrangeira.
