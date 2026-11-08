# Cadastro inicial da UTFPR

`professors.csv` contém os professores usados pelo comando
`import-utfpr-staff`, junto com a organização e a unidade organizacional
padrão.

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

A carga usa o modelo organizacional:

| Tabela | Registro |
| --- | --- |
| `organization` | Universidade Tecnológica Federal do Paraná, com `kind = 'university'` |
| `organizational_unit_type` | tipo raiz `Departamento` (`parent_type_id IS NULL`) na organização |
| `organizational_unit` | Departamento de Informática, com `type_id` do tipo raiz e `parent_id IS NULL` |
| `professors` | um registro por nome do CSV, vinculado por `organizational_unit_id` |

A organização e a unidade organizacional padrão podem ser trocadas pelos flags
`-organization` e `-organizational-unit`. O tipo raiz `Departamento` é criado
ou reutilizado automaticamente na organização informada.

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

Para trocar a organização ou a unidade organizacional:

```bash
just api import-utfpr-staff \
  '-organization="Outra Universidade"' \
  '-organizational-unit="Departamento de Computação"'
```

As aspas internas são necessárias para o `just` preservar nomes com espaços.

A importação é idempotente: organização, tipo raiz, unidade organizacional e
professores são localizados pelo nome entre os registros ativos
(`deleted_at IS NULL`) antes da inserção, então repetir o comando não cria
duplicatas. Tudo é gravado em uma única transação.
