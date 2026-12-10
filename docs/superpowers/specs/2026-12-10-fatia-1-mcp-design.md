# lazyreq — Fatia 1: o Claude faz a requisição (design)

Base: `docs/spec.md`. Este documento define a **primeira fatia** do lazyreq e
só ela. O que não estiver aqui segue a spec e vem em fatias posteriores.

## 1. Intenção

Pronto de ponta a ponta = **eu peço ao Claude algo como "testa a criação de
audiência" e ele encontra o request certo e o executa**, com a auth resolvida
pelo lazyreq e sem nunca ver o valor de um segredo. Depois, o que ele
descobriu e funcionou ele salva, para reusar.

Esta fatia existe para validar esse fluxo o quanto antes, com collections
escritas à mão. Importadores, runner e auth por comando vêm depois.

## 2. Objetivos, não-objetivos, anti-objetivos

**Objetivos**
- O Claude Code, via MCP, consegue: listar/buscar requests, ver detalhes,
  executar, executar request avulsa relativa ao `base_url` e salvar o que
  aprendeu.
- Segredos guardados no keychain do SO, usados na request, nunca devolvidos.
- Instalação no Claude Code com um comando.

**Não-objetivos (ficam para depois)**
- Importadores (OpenAPI, Postman, cURL…), `lazy export`.
- Auth `command`, `oauth2_client_credentials`, `request`, e o `lazy trust`.
- Asserts, captures, runner de pasta (`run_folder`), relatórios JUnit/JSON.
- `run_protected`, elicitation.
- SQLite: índice FTS5, histórico persistente, `history`/`response`.
- Cookie jar, TLS customizado/mTLS, proxy por env, multipart, HTTP/2 explícito.
- `select` (jsonpath) e esqueleto de body grande.
- `lazy mv`, environment global (`<root>/env/`), `mcp install` para outros
  clientes além do Claude Code, goreleaser/distribuição, alias `lazy` instalado.

**Anti-objetivos (falha mesmo que "funcione")**
- O valor de um segredo aparece em qualquer saída para a IA (resposta, header,
  erro, `env_status`, YAML salvo).
- Credenciais saem para um host diferente do `base_url` da collection.
- A IA consegue escrever (POST/PUT/PATCH/DELETE) num environment protegido.

## 3. Abordagens consideradas

- **A) Núcleo + MCP, YAML à mão** — escolhida. Caminho mais curto até o
  Claude fazer a requisição; custo: os primeiros requests são escritos à mão.
- B) A + import OpenAPI — enche as collections de cara, mas gerar bodies a
  partir de schema atrasa a primeira validação do fluxo.
- C) Só `run_raw` + `save`, sem collections — mais rápido, mas o Claude volta a
  adivinhar endpoints, o oposto do núcleo da ideia.

## 4. Decisões já tomadas (da spec, valem aqui)

Go, binário único `lazyreq`; Linux e macOS; YAML como fonte da verdade; escopos
global (`~/.config/lazyreq/`) e local (`.lazyreq/` achado subindo do cwd, local
vence em conflito de nome); layout de pastas da spec §2; segredos via
`zalando/go-keyring` com chave `lazyreq/<escopo>/<collection>/<env>/<var>`;
MCP com `modelcontextprotocol/go-sdk` (stdio); CLI com cobra; arquitetura
`cmd/lazyreq`, `internal/core`, `internal/cli`, `internal/mcp` (o núcleo não
depende de interface); sem JS.

## 5. Design da fatia

### 5.1 Arquivos

`collection.yaml`
```yaml
description: API de campanhas e audiências
base_url: https://api.local:8080/v1
auth:
  type: bearer            # bearer | basic | apikey | none
  token: "{{api_token}}"
  # basic:  username: "{{user}}", password: "{{pass}}"
  # apikey: in: header|query, name: X-API-Key, value: "{{api_key}}"
vars:
  api_token: { secret: true }
  tenant: { value: acme, description: Tenant padrão }
```

`environments/<env>.yaml`
```yaml
base_url: https://staging.api.com/v1   # opcional, sobrescreve o da collection
protected: false                        # false | confirm | readonly
vars:
  tenant: { value: acme-staging }
  api_token: { secret: true }
```

Request: formato da spec §3. Nesta fatia são lidos `name`, `description`,
`tags`, `method`, `path`, `headers`, `query`, `body` (`json` | `text` |
`form`), `vars` (description/example), `auth` (override, inclusive
`type: none`), `examples`, `origin`, `verified`. **Campos desconhecidos ou
futuros (`asserts`, `capture`, `seq`, `scripts_unsupported`…) são ignorados
sem erro**, para que arquivos de fatias futuras continuem válidos.

*(Decisão minha)* Escopos: se a mesma collection existe no global e no
local, a **local substitui a global inteira** (sem mesclar requests). O
`[global|local]` do `list` é por collection.

Identificador de request: `<collection>/<caminho-relativo-em-requests/ sem .yaml>`,
ex. `audiencias/create-audience` ou `audiencias/admin/purge`.

Uma variável também pode ser escrita de forma curta: `tenant: acme` equivale a
`tenant: { value: acme }`.

### 5.2 Variáveis

- Sintaxe `{{nome}}` em `path`, `headers`, `query`, `body` e campos de `auth`.
- Dinâmicas: `{{$uuid}}`, `{{$timestamp}}` (unix s), `{{$isoTimestamp}}`,
  `{{$randomInt}}`, `{{$randomEmail}}`.
- Resolução (mais forte → mais fraca): **override da chamada → environment →
  collection**. (Runtime/captures e global entram em fatias futuras.)
- **`base_url` não é variável:** vem do environment ou da collection e não
  pode ser sobrescrito na chamada. Variáveis marcadas `secret` também não
  aceitam override — a chamada que tentar recebe erro.
- **Onde segredos podem ser usados** (decidido com o usuário): em arquivos
  escritos pelo humano (`origin` ≠ `ai`: `collection.yaml`, environments e
  requests), um segredo pode aparecer em qualquer campo — auth, headers, query
  ou body. No que vem da IA — `run_raw`, `body_patch`, overrides de `vars` e
  requests com `origin: ai` — `{{segredo}}` é **recusado com erro**; esses
  só recebem segredos através do bloco `auth` da collection. A expansão não é
  recursiva: o valor de uma variável não é reprocessado como template (um
  override `"{{api_token}}"` vira o texto literal e, mesmo assim, é recusado).
- Variável sem valor: a request **não é enviada**; volta
  `missing: [{name, description, example}]`. Segredo sem valor volta como
  `missing` com a dica `lazy secret set <collection>/<env> <var>`.

### 5.3 Environment ativo

Ordem: argumento `env` da chamada → env ativo da collection → env ativo
global → se a collection tiver exatamente um environment, ele → se a
collection não tiver nenhum environment, só as vars da collection.
- Env passado na chamada ou ativo da collection e inexistente nela = erro.
- *(Decisão minha)* O env ativo **global** inexistente na collection é
  ignorado e a ordem segue adiante; isso permite um default global sem quebrar
  collections que não o têm.
- *(Decisão minha, por segurança)* Collection com 2+ environments e nenhum
  escolhido = **erro** pedindo `env` (lista os disponíveis). Nunca cai em
  silêncio no `base_url` da collection, que pode ser prod.
Estado guardado em `~/.local/state/lazyreq/state.json`
(`{ "default_env": "...", "collections": { "audiencias": "staging" } }`).

### 5.4 Segredos

- `lazy secret set <collection>[/<env>] <var>` lê o valor por prompt sem eco
  (ou stdin quando não é TTY). `lazy secret rm` remove. Sem `/<env>` = segredo
  da collection (declarado no `collection.yaml`), que vale para todos os
  environments; o do env tem prioridade.
- *(Decisão minha)* Chave no keychain:
  `lazyreq/<escopo>/<collection>/<env|_>/<var>`, onde `<escopo>` é `global`
  ou `local-<12 primeiros hex do sha256 do caminho absoluto da raiz do repo>`.
  Assim, dois repos com uma collection local de mesmo nome não compartilham
  segredos. A collection é resolvida como no loader (local vence);
  `--global` força o escopo global.
- Se o keychain não estiver disponível (sem Secret Service no Linux), usa
  `~/.local/state/lazyreq/secrets.json` com permissão 0600 e avisa no stderr
  da CLI. (A senha mestra criptografada da spec fica para depois.)
- **Mascaramento:** todo valor secreto resolvido, e todo valor de auth
  derivado (header `Authorization` completo, base64 do basic, apikey), é
  substituído por `•••` em qualquer texto devolvido à IA: status line, headers,
  body, mensagens de erro, examples gravados pelo `save`.

### 5.5 Executor e trava de host

- `net/http` padrão, timeout 30s (configurável em `collection.yaml`
  `timeout:`), sem retry.
- `path` precisa começar com `/`; URL absoluta em `path` é recusada. A URL
  final = `base_url` + `path` + `query`. O host:porta e o esquema finais têm
  que ser os do `base_url` — senão erro, nada é enviado.
- Redirects seguidos (máx. 10) dentro do mesmo host. **Redirect para outro
  host não é seguido quando a request carrega qualquer segredo** (via auth ou
  via campo de arquivo humano): devolve o 3xx com o `Location`. Sem segredo
  envolvido, segue normalmente.
- `body.json` → `Content-Type: application/json`; `form` →
  `application/x-www-form-urlencoded`; `text` → `text/plain` salvo header
  explícito.

### 5.6 Proteção

- `protected: readonly` → só GET/HEAD/OPTIONS; escrita é recusada.
- `protected: confirm` → no MCP, escrita é **recusada** nesta fatia com a
  mensagem "environment protegido; rode `lazy run <id> --env <env>` no
  terminal". Na CLI, `lazy run` pede confirmação `y/N` antes de escrever.
- Vale para `run` e `run_raw`.

### 5.7 Ferramentas MCP

| Tool | Entrada | Comportamento |
|---|---|---|
| `list` | `collection?` | Uma linha por request: `id  METHOD path — 1ª frase da descrição  [global|local]`. Sem `collection` e acima de 50 requests: árvore com contagens + sugestão de `search`. |
| `search` | `query` | Top 10 com descrição completa. Ver 5.8. |
| `get` | `request`, `env?` | Request completa (YAML) + vars com origem resolvida e quais faltam no env efetivo; segredos como `•••`. |
| `run` | `request`, `env?`, `vars?`, `body_patch?` | Executa. `body_patch` = JSON merge patch (RFC 7386) sobre `body.json`. |
| `run_raw` | `collection`, `method`, `path`, `env?`, `headers?`, `query?`, `body?`, `vars?` | Request avulsa relativa ao `base_url`, herdando a auth da collection. Templates `{{var}}` permitidos. |
| `save` | `run_id`, `collection`, `name`, `description`, `id?`, `tags?`, `vars?` | Ver 5.9. |
| `env_status` | `collection?` | Env efetivo por collection, vars com valor, segredos como `•••` ou "não definido". |

Saída de `run`/`run_raw` (texto, formato da spec §8 sem asserts/captures):
```
POST /campaigns/42/audiences → 201 Created (312ms) [env: staging]
headers: content-type: application/json, x-request-id: abc123
body (1.2 KB): { ... }
run_id: r_7f3a
```
- Headers mostrados: content-type, location, *request-id*, *rate-limit*.
- Body acima de 8 KB: primeiros 8 KB + `… (truncado, 52.1 KB no total)`.
- Erro de rede/timeout: mensagem clara, mascarada, sem `run_id` salvável.

**Instructions do servidor MCP:** "Antes de usar curl ou adivinhar endpoints
de uma API, use `search` ou `list` do lazyreq. Use `get` para ver vars e
exemplos. Para endpoints que não existem na collection, use `run_raw`. Depois
que algo novo funcionar, use `save` com uma descrição útil."

### 5.8 Busca (sem SQLite nesta fatia)

Busca em memória, recarregando os YAML a cada chamada:
normaliza (minúsculas, sem acento), quebra a query em termos, e cada termo
pontua por match de substring com pesos: `name`/`tags` 5, `description` 3,
`method`+`path` 2, chaves do body/query/vars 1, nome da collection/pasta 1.
Ordena por soma, empate por id. O FTS5 da spec substitui isso quando entrar o
SQLite (histórico); a interface `Search(query) []Result` não muda.

### 5.9 `save`

- `run_id` aponta para uma execução **desta sessão do servidor** (memória,
  últimas 50 execuções). Precisa ter retornado 2xx; senão erro.
- O YAML é gerado a partir da **forma template** (com `{{var}}`), nunca dos
  valores resolvidos — segredos não vão para o disco. *(Decisão minha)* Vale
  para `run_raw` e para `run`; no `run`, o template é o request guardado com o
  `body_patch` aplicado. Cada execução em memória guarda: template, overrides
  de vars (não secretos), env e a resposta.
- *(Decisão minha)* Vars passadas na chamada viram `example` na declaração
  `vars` do request salvo, não `value` (costumam ser IDs do env). Rodar de novo
  exige passá-las ou devolve `missing` com o exemplo — o teste de integração
  passa as vars no `run` final.
- `description` obrigatória e não vazia. `name` obrigatório.
- `id` default = slug do `name` (`Criar audiência` → `criar-audiencia`).
- Grava em `requests/<id>.yaml` da collection existente (no escopo onde ela
  está), com `origin: ai`, `verified: false`, e `examples: [{name: sucesso,
  status, body}]` com o body mascarado e cortado em 4 KB.
- Se o arquivo já existir: sobrescreve só se `origin: ai`; caso contrário,
  erro. Collection inexistente: erro (collections são criadas pelo humano).
- `vars` (description/example por var) é opcional; vars usadas sem
  declaração entram com description vazia.
- A IA não pode mandar bloco `auth` no `save` — o request herda o da
  collection.

### 5.10 CLI

```
lazy init                                  # cria .lazyreq/collections/
lazy ls [collection]
lazy search <query>
lazy run <collection/request> [--env X] [-v k=v]...
lazy env use <env> [--collection X]
lazy env status
lazy secret set|rm <collection>/<env> <var>
lazy mcp                                   # servidor stdio
lazy mcp install claude-code               # roda `claude mcp add --scope user lazyreq -- <caminho-absoluto-do-binário> mcp`
```
`lazy run` imprime o mesmo formato do MCP, mascarando sempre (a CLI pode ser
rodada pela própria IA via shell). Variável faltando na CLI: prompt
interativo; sem TTY, erro com a lista.

## 6. Limite do isolamento

O isolamento vale para o canal MCP e para a saída da CLI. Um agente com
acesso ao shell como o mesmo usuário do SO ainda conseguiria ler o keychain
(`secret-tool`) ou o arquivo de fallback. Fechar isso está fora do escopo do
lazyreq; a regra de permissão sugerida pelo `mcp install` e as permissões do
cliente são a defesa nesse caso. O mascaramento pega o valor exato (e as
formas de auth derivadas listadas acima), não variações codificadas pelo
servidor.

## 7. Testes

- Unitários no `core`: parser/loader (inclusive campos desconhecidos e
  escopos global+local), resolução de vars e envs, dinâmicas, trava de host,
  remoção de auth em redirect, mascaramento, proteção, busca, geração do YAML
  do `save`.
- Integração: `httptest.Server` + servidor MCP com transporte em memória do
  go-sdk, cobrindo o fluxo `search → get → run → run_raw → save → run` do
  request salvo.
- Keychain atrás de uma interface `SecretStore`, com fake em memória nos
  testes.
- Raízes global/local/estado configuráveis por variável de ambiente
  (`LAZYREQ_HOME`, `LAZYREQ_STATE`) para os testes não tocarem no `$HOME`.

## 8. Deixado para quem implementa

Nomes internos de pacotes/tipos, biblioteca YAML (preservar ordem de chaves é
desejável no `save`), formato exato de mensagens de erro, layout da árvore do
`list`.
