# Cadastro inicial da UTFPR

`professors.csv` contém os professores usados pelo comando
`import-utfpr-staff`, junto com a instituição e o departamento padrão.

## Formato

```csv
name
Rita Cristina Galarraga Berardi
Maria Claudia Figueiredo Pereira Emer
```

Cada linha tem apenas o nome completo do professor. Nomes vazios são ignorados
e nomes repetidos são rejeitados. O cabeçalho deve ser `name`.

Os nomes vêm da lista de professores do Departamento de Informática da UTFPR.
Quando a origem traz um mnemônico antes do hífen (por exemplo,
`RITA CRISTINA - Rita Cristina Galarraga Berardi`), apenas o nome completo
depois do hífen é mantido. Linhas sem nome (`DAINF -`, `DAINF 1 -`,
`DAINF 2 -`) não são professores e ficam fora do CSV.

## Modelo

A carga usa as tabelas já existentes:

| Tabela | Registro |
| --- | --- |
| `institutions` | Universidade Tecnológica Federal do Paraná |
| `departments` | Departamento de Informática |
| `professors` | um registro por nome do CSV |

A instituição e o departamento padrão podem ser trocados pelos flags
`-institution` e `-department`.

## Carga

```bash
just api migrate up
just api import-utfpr-staff
```

Para apenas validar o CSV, sem gravar:

```bash
just api import-utfpr-staff -dry-run
```

Para usar outro arquivo:

```bash
just api import-utfpr-staff -csv /caminho/professors.csv
```

A importação é idempotente: instituição, departamento e professores são
localizados pelo nome antes da inserção, então repetir o comando não cria
duplicatas.
